// API client: one persistent HTTP client + typed endpoint helpers.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// APIBase is the upstream turath.io API base, overridable via env.
var APIBase = strings.TrimRight(envOr("TURATH_API_BASE", "https://api.turath.io/"), "/") + "/"

const apiVer = 3

var (
	searchTTL = envDur("TURATH_SEARCH_TTL", 5*time.Minute)
	pageTTL   = envDur("TURATH_PAGE_TTL", time.Hour)
	bookTTL   = envDur("TURATH_BOOK_TTL", 24*time.Hour)
	authorTTL = envDur("TURATH_AUTHOR_TTL", 24*time.Hour)
	snipLen   = envInt("TURATH_SNIPPET_LEN", 600)
)

// shared cache: search short, pages medium, books/authors long.
var apiCache = NewTTLCache(searchTTL, 4096)

// HTTPTimeout is the per-request timeout, overridable via TURATH_HTTP_TIMEOUT
// (seconds, or a Go duration such as "20s").
var HTTPTimeout = envDur("TURATH_HTTP_TIMEOUT", 15*time.Second)

// httpClient is created once and reused by every tool call (HTTP/2 + keepalive).
var httpClient = &http.Client{
	Timeout: HTTPTimeout,
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
		ForceAttemptHTTP2:   true,
	},
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}

func envDur(k string, d time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Second
		}
		if dur, err := time.ParseDuration(v); err == nil {
			return dur
		}
	}
	return d
}

// getJSON performs a cached GET and decodes the JSON body.
func getJSON(path string, params map[string]string, ttl time.Duration) (map[string]any, error) {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteString(path)
	sb.WriteByte('?')
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(params[k])
	}
	cacheKey := sb.String()
	if hit := apiCache.Get(cacheKey); hit != nil {
		if m, ok := hit.(map[string]any); ok {
			return m, nil
		}
	}

	u, err := url.Parse(APIBase + strings.TrimPrefix(path, "/"))
	if err != nil {
		return nil, err
	}
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "turath-mcp-go/0.2.0")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("turath.io API returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	apiCache.Set(cacheKey, data, ttl)
	return data, nil
}

// parseMeta handles the API's meta field: usually a JSON string, sometimes an object.
func parseMeta(v any) map[string]any {
	switch m := v.(type) {
	case map[string]any:
		return m
	case string:
		var out map[string]any
		if err := json.Unmarshal([]byte(m), &out); err == nil {
			return out
		}
	}
	return map[string]any{}
}

// cleanSnippet strips <em> highlight tags, collapses whitespace, caps length.
func cleanSnippet(s string, limit int) string {
	s = strings.ReplaceAll(s, "<em>", "")
	s = strings.ReplaceAll(s, "</em>", "")
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > limit {
		r = r[:limit]
	}
	return string(r)
}

func str(m map[string]any, k string) string {
	if s, ok := m[k].(string); ok {
		return s
	}
	return ""
}

func num(m map[string]any, k string) float64 {
	switch n := m[k].(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	}
	return 0
}

// AppBase is the human-readable web app base for deep links.
var AppBase = strings.TrimRight(envOr("TURATH_APP_BASE", "https://app.turath.io"), "/")

// BookURL returns the human-openable link for a book.
func BookURL(bookID int) string {
	return fmt.Sprintf("%s/book/%d", AppBase, bookID)
}

// PageURL returns the human-openable deep link for a book page.
// pg is the API page number, which the web app accepts as ?page=.
func PageURL(bookID, pg int) string {
	return fmt.Sprintf("%s/book/%d?page=%d", AppBase, bookID, pg)
}

// SearchHit is one slim search result.
type SearchHit struct {
	BookID   int      `json:"book_id"`
	AuthorID int      `json:"author_id"`
	Page     any      `json:"page"`
	Vol      string   `json:"vol"`
	Book     string   `json:"book"`
	Author   string   `json:"author"`
	Headings []string `json:"headings"`
	Snippet  string   `json:"snippet"`
	URL      string   `json:"url"`
}

// apiSearch queries /search and returns count + slim hits.
func apiSearch(q string, page, book, author, category int, sort string, precision int) (int, []SearchHit, error) {
	params := map[string]string{"q": q, "ver": strconv.Itoa(apiVer)}
	if page > 1 {
		params["page"] = strconv.Itoa(page)
	}
	if book > 0 {
		params["book"] = strconv.Itoa(book)
	}
	if author > 0 {
		params["author"] = strconv.Itoa(author)
	}
	if category > 0 {
		params["cat_id"] = strconv.Itoa(category)
	}
	if sort != "" {
		params["sort"] = sort
	}
	if precision > 0 {
		params["precision"] = strconv.Itoa(precision)
	}
	raw, err := getJSON("search", params, searchTTL)
	if err != nil {
		return 0, nil, err
	}
	var hits []SearchHit
	if arr, ok := raw["data"].([]any); ok {
		for _, item := range arr {
			h, ok := item.(map[string]any)
			if !ok {
				continue
			}
			meta := parseMeta(h["meta"])
			headings := []string{}
			if ha, ok := meta["headings"].([]any); ok {
				for _, hh := range ha {
					if s, ok := hh.(string); ok {
						headings = append(headings, s)
						if len(headings) == 3 {
							break
						}
					}
				}
			}
			snip := str(h, "snip")
			if snip == "" {
				snip = str(h, "text")
			}
			var pg any
			if p, ok := meta["page"]; ok {
				pg = p
			}
			bookID := int(num(h, "book_id"))
			pgInt := 0
			switch v := pg.(type) {
			case float64:
				pgInt = int(v)
			case int:
				pgInt = v
			}
			url := BookURL(bookID)
			if pgInt > 0 {
				url = PageURL(bookID, pgInt)
			}
			hits = append(hits, SearchHit{
				BookID:   bookID,
				AuthorID: int(num(h, "author_id")),
				Page:     pg,
				Vol:      str(meta, "vol"),
				Book:     str(meta, "book_name"),
				Author:   str(meta, "author_name"),
				Headings: headings,
				Snippet:  cleanSnippet(snip, snipLen),
				URL:      url,
			})
		}
	}
	return int(num(raw, "count")), hits, nil
}

// PageResult is one full book page.
type PageResult struct {
	BookID   int      `json:"book_id"`
	Page     any      `json:"page"`
	Vol      string   `json:"vol"`
	Book     string   `json:"book"`
	Author   string   `json:"author"`
	Headings []string `json:"headings"`
	Text     string   `json:"text"`
	URL      string   `json:"url"`
}

func apiPage(bookID, pg int) (*PageResult, error) {
	raw, err := getJSON("page", map[string]string{
		"book_id": strconv.Itoa(bookID), "pg": strconv.Itoa(pg), "ver": strconv.Itoa(apiVer),
	}, pageTTL)
	if err != nil {
		return nil, err
	}
	meta := parseMeta(raw["meta"])
	headings := []string{}
	if ha, ok := meta["headings"].([]any); ok {
		for _, hh := range ha {
			if s, ok := hh.(string); ok {
				headings = append(headings, s)
			}
		}
	}
	var page any = pg
	if p, ok := meta["page"]; ok {
		page = p
	}
	return &PageResult{
		BookID: bookID, Page: page, Vol: str(meta, "vol"),
		Book: str(meta, "book_name"), Author: str(meta, "author_name"),
		Headings: headings, Text: str(raw, "text"),
		URL: PageURL(bookID, pg),
	}, nil
}

// BookResult is book metadata + table of contents.
type BookResult struct {
	Meta     any    `json:"meta"`
	Stats    any    `json:"stats"`
	Headings any    `json:"headings"`
	URL      string `json:"url"`
}

func apiBook(bookID, headingsLimit int) (*BookResult, error) {
	raw, err := getJSON("book", map[string]string{
		"id": strconv.Itoa(bookID), "include": "indexes", "ver": strconv.Itoa(apiVer),
	}, bookTTL)
	if err != nil {
		return nil, err
	}
	var headings []any
	if idx, ok := raw["indexes"].(map[string]any); ok {
		if ha, ok := idx["headings"].([]any); ok {
			headings = ha
		}
	}
	if headingsLimit < 0 {
		headingsLimit = 0
	}
	if headingsLimit < len(headings) {
		headings = headings[:headingsLimit]
	}
	stats := map[string]any{"headings": len(headings)}
	if idx, ok := raw["indexes"].(map[string]any); ok {
		if v, ok := idx["volumes"]; ok {
			stats["volumes"] = v
		}
		if v, ok := idx["pdfs"]; ok {
			stats["pdfs"] = v
		}
		// full heading count before truncation
		if ha, ok := idx["headings"].([]any); ok {
			stats["headings"] = len(ha)
		}
	}
	return &BookResult{Meta: raw["meta"], Stats: stats, Headings: headings, URL: BookURL(bookID)}, nil
}

// AuthorResult is an author record.
type AuthorResult struct {
	ID                 any    `json:"id"`
	Name               string `json:"name"`
	IsDeleted          any    `json:"is_deleted"`
	Biography          string `json:"biography"`
	BiographyTruncated bool   `json:"biography_truncated"`
}

func apiAuthor(authorID int) (*AuthorResult, error) {
	raw, err := getJSON("author", map[string]string{
		"id": strconv.Itoa(authorID), "ver": strconv.Itoa(apiVer),
	}, authorTTL)
	if err != nil {
		return nil, err
	}
	bio := str(raw, "biography")
	if bio == "" {
		bio = str(raw, "info")
	}
	rb := []rune(bio)
	truncated := len(rb) > 2000
	if truncated {
		rb = rb[:2000]
	}
	return &AuthorResult{
		ID: raw["id"], Name: str(raw, "name"), IsDeleted: raw["is_deleted"],
		Biography: string(rb), BiographyTruncated: truncated,
	}, nil
}
