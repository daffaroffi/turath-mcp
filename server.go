// MCP server: 5 tools over stdio using the official Go SDK.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// envelope wraps every tool result: {"ok": true, ...} or {"ok": false, ...}.
func envelope(ok bool, data map[string]any, errMsg string) string {
	out := map[string]any{"ok": ok}
	if ok {
		for k, v := range data {
			out[k] = v
		}
	} else {
		out["error"] = errMsg
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func textResult(s string) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: s}},
	}, nil, nil
}

type searchArgs struct {
	Q         string `json:"q" jsonschema:"search query, Arabic works best,required"`
	Page      *int   `json:"page,omitempty" jsonschema:"result page starting at 1"`
	Book      *int   `json:"book,omitempty" jsonschema:"filter by book id, 0 means all"`
	Author    *int   `json:"author,omitempty" jsonschema:"filter by author id, 0 means all"`
	Category  *int   `json:"category,omitempty" jsonschema:"filter by category id, 0 means all"`
	Sort      *string `json:"sort,omitempty" jsonschema:"sort strategy, empty for default"`
	Precision *int   `json:"precision,omitempty" jsonschema:"1 for stricter matching"`
}

func iVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func sVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func searchHandler(_ context.Context, _ *mcp.CallToolRequest, a searchArgs) (*mcp.CallToolResult, any, error) {
	if a.Q == "" {
		return textResult(envelope(false, nil, "empty q — provide a search query"))
	}
	page := iVal(a.Page)
	if page < 1 {
		page = 1
	}
	count, hits, err := apiSearch(a.Q, page, iVal(a.Book), iVal(a.Author), iVal(a.Category), sVal(a.Sort), iVal(a.Precision))
	if err != nil {
		return textResult(envelope(false, nil, fmt.Sprintf("%T: %v", err, err)))
	}
	if hits == nil {
		hits = []SearchHit{}
	}
	return textResult(envelope(true, map[string]any{
		"q": a.Q, "count": count, "page": page, "results": hits,
	}, ""))
}

type pageArgs struct {
	BookID int `json:"book_id" jsonschema:"book id from turath_search,required"`
	Pg     int `json:"pg" jsonschema:"page number,required"`
}

func pageHandler(_ context.Context, _ *mcp.CallToolRequest, a pageArgs) (*mcp.CallToolResult, any, error) {
	if a.BookID <= 0 || a.Pg <= 0 {
		return textResult(envelope(false, nil, "book_id and pg must be > 0"))
	}
	p, err := apiPage(a.BookID, a.Pg)
	if err != nil {
		return textResult(envelope(false, nil, fmt.Sprintf("%T: %v", err, err)))
	}
	if p.Text == "" && p.Book == "" {
		return textResult(envelope(false, nil, fmt.Sprintf("page not found (book %d, pg %d)", a.BookID, a.Pg)))
	}
	b, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return textResult(envelope(true, m, ""))
}

type bookArgs struct {
	BookID        int  `json:"book_id" jsonschema:"book id from turath_search,required"`
	HeadingsLimit *int `json:"headings_limit,omitempty" jsonschema:"cap the heading list, 0 for none, max 2000"`
}

func bookHandler(_ context.Context, _ *mcp.CallToolRequest, a bookArgs) (*mcp.CallToolResult, any, error) {
	if a.BookID <= 0 {
		return textResult(envelope(false, nil, "book_id must be > 0"))
	}
	limit := iVal(a.HeadingsLimit)
	if a.HeadingsLimit == nil {
		limit = 100
	}
	if limit < 0 {
		limit = 0
	}
	if limit > 2000 {
		limit = 2000
	}
	b, err := apiBook(a.BookID, limit)
	if err != nil {
		return textResult(envelope(false, nil, fmt.Sprintf("%T: %v", err, err)))
	}
	jb, _ := json.Marshal(b)
	var m map[string]any
	_ = json.Unmarshal(jb, &m)
	m["book_id"] = a.BookID
	return textResult(envelope(true, m, ""))
}

type authorArgs struct {
	AuthorID int `json:"author_id" jsonschema:"author id from turath_search or book info,required"`
}

func authorHandler(_ context.Context, _ *mcp.CallToolRequest, a authorArgs) (*mcp.CallToolResult, any, error) {
	if a.AuthorID <= 0 {
		return textResult(envelope(false, nil, "author_id must be > 0"))
	}
	au, err := apiAuthor(a.AuthorID)
	if err != nil {
		return textResult(envelope(false, nil, fmt.Sprintf("%T: %v", err, err)))
	}
	if au.Name == "" && au.Biography == "" {
		return textResult(envelope(false, nil, fmt.Sprintf("author %d not found", a.AuthorID)))
	}
	jb, _ := json.Marshal(au)
	var m map[string]any
	_ = json.Unmarshal(jb, &m)
	return textResult(envelope(true, m, ""))
}

type noArgs struct{}

func statusHandler(_ context.Context, _ *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, any, error) {
	reachable := map[string]any{"reachable": false}
	if _, err := getJSON("search", map[string]string{"q": "test", "ver": "3"}, time.Second*20); err == nil {
		reachable = map[string]any{"reachable": true, "status_code": 200}
	} else {
		reachable["error"] = fmt.Sprintf("%T: %v", err, err)
	}
	entries, hits, misses := apiCache.Stats()
	data := map[string]any{
		"api_base": APIBase,
		"cache":    map[string]any{"entries": entries, "hits": hits, "misses": misses},
	}
	for k, v := range reachable {
		data[k] = v
	}
	return textResult(envelope(true, data, ""))
}

// Run starts the MCP server over stdio.
func Run() {
	server := mcp.NewServer(&mcp.Implementation{Name: "turath-mcp", Version: "0.2.0"}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "turath_search",
		Description: "Search text across the whole turath.io corpus (classical Arabic/Islamic books). Returns total count + slim hits (book, author, page, volume, snippet).",
	}, searchHandler)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "turath_page",
		Description: "Read one book page: title, author, headings, volume, full text.",
	}, pageHandler)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "turath_book",
		Description: "Book info + table of contents: edition metadata, heading count, volumes, PDFs.",
	}, bookHandler)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "turath_author",
		Description: "Author biography: name, id, summary (2,000 chars).",
	}, authorHandler)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "turath_status",
		Description: "Health check: api.turath.io reachability + cache stats.",
	}, statusHandler)

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Printf("Server failed: %v", err)
		os.Exit(1)
	}
}
