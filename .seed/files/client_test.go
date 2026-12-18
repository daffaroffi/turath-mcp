package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func withAPIBase(t *testing.T, base string) {
	t.Helper()
	oldBase, oldCache := APIBase, apiCache
	APIBase = base
	apiCache = NewTTLCache(time.Minute, 64)
	t.Cleanup(func() {
		APIBase = oldBase
		apiCache = oldCache
	})
}

func TestGetJSONCachesResponses(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/search" {
			t.Errorf("path = %q, want /search", r.URL.Path)
		}
		if r.URL.Query().Get("q") != "test" {
			t.Errorf("q = %q, want test", r.URL.Query().Get("q"))
		}
		_, _ = w.Write([]byte(`{"count": 7, "data": []}`))
	}))
	defer srv.Close()
	withAPIBase(t, srv.URL+"/")

	first, err := getJSON("search", map[string]string{"q": "test", "ver": "3"}, time.Minute)
	if err != nil {
		t.Fatalf("first getJSON: %v", err)
	}
	if first["count"] != float64(7) {
		t.Fatalf("count = %v, want 7", first["count"])
	}
	second, err := getJSON("search", map[string]string{"ver": "3", "q": "test"}, time.Minute)
	if err != nil {
		t.Fatalf("second getJSON: %v", err)
	}
	if second["count"] != float64(7) {
		t.Fatalf("cached count = %v, want 7", second["count"])
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Fatalf("server calls = %d, want 1 (second call must hit cache)", n)
	}
}

func TestGetJSONErrorsOnNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer srv.Close()
	withAPIBase(t, srv.URL+"/")

	_, err := getJSON("page", map[string]string{"book_id": "1", "pg": "1", "ver": "3"}, time.Minute)
	if err == nil {
		t.Fatal("expected an error for a 502 response")
	}
	if got := err.Error(); got != "turath.io API returned 502" {
		t.Fatalf("error = %q, want %q", got, "turath.io API returned 502")
	}
}

func TestDeepLinkURLs(t *testing.T) {
	if got := BookURL(42); got != "https://app.turath.io/book/42" {
		t.Fatalf("BookURL = %q", got)
	}
	if got := PageURL(42, 7); got != "https://app.turath.io/book/42?page=7" {
		t.Fatalf("PageURL = %q", got)
	}
}

func TestParseMetaAndSnippet(t *testing.T) {
	fromString := parseMeta(`{"book_name":"Al-Ghul","vol":"1"}`)
	if got := str(fromString, "book_name"); got != "Al-Ghul" {
		t.Fatalf("parseMeta(string) book_name = %q", got)
	}
	fromMap := parseMeta(map[string]any{"page": float64(22)})
	if got := num(fromMap, "page"); got != 22 {
		t.Fatalf("parseMeta(map) page = %v", got)
	}
	snip := cleanSnippet("  <em>الغول</em>   wa al-ghul  ", 8)
	if snip != "الغول wa" {
		t.Fatalf("cleanSnippet = %q", snip)
	}
}
