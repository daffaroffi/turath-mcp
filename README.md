<p align="center">
  <img src="assets/banner.png" alt="Appturath Model Context Protocol" width="640" />
</p>

# turath-mcp

[![Go 1.22+](https://img.shields.io/badge/go-1.22%2B-blue.svg)](https://go.dev/)
[![MCP](https://img.shields.io/badge/MCP-stdio-green.svg)](https://modelcontextprotocol.io/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A fast [Model Context Protocol](https://modelcontextprotocol.io/) server for the
entire [turath.io](https://app.turath.io) corpus — thousands of classical
Arabic/Islamic books, searchable and readable through 5 tools.

Single static binary, ~25–55 ms startup, no runtime needed. Built on the public
turath.io API (`api.turath.io`, v3), with the endpoint map taken from
[`turath-sdk`](https://github.com/ragaeeb/turath-sdk) by Ragaeeb Haq.

## Why fast

| Technique | Effect |
|---|---|
| One persistent `http.Client` (HTTP/2 + keepalive) | No handshake/TLS setup per call |
| Per-endpoint in-memory TTL cache | Repeat queries answer in ~10 ms end-to-end over stdio |
| Slim search payloads (~460 B/hit, 600-char snippets) | Full text loaded on demand via `turath_page` |
| Human-openable deep links on every result | `url` field: book → `/book/{id}`, page/hit → `/book/{id}?page={pg}` |
| Compiled Go binary | ~25–55 ms startup vs 3.4 s for the Python version (~100x) |

Measured live (`benchmarks/bench.sh --query "الغول"`, 5,016 hits):

| Operation | Cold | Cached | Notes |
|---|---|---|---|
| startup | 54.8 ms | — | spawn + initialize roundtrip |
| search | ~320 ms | ~11 ms | 20 slim hits (~460 B/hit) |
| page | ~58 ms | ~8 ms | full text, 3,741 chars |
| book info | ~167 ms | 24 h TTL | 4,348 headings |
| author | ~69 ms | 24 h TTL | biography up to 2,000 chars |

Reproduce: `go build -o turath-mcp . && ./benchmarks/bench.sh`
(writes `benchmarks/results.json`).

## Quick start

```bash
git clone <this-repo> && cd turath-mcp
go build -o turath-mcp .
```

No dependencies to install at runtime — the binary is self-contained.

Hermes `mcp.json`:

```json
{ "turath": { "type": "local",
  "command": ["/path/to/turath-mcp/turath-mcp"],
  "enabled": true } }
```

Claude Desktop: same path as `command`, no `args` needed.

## Tools

| Tool | Arguments | Returns |
|---|---|---|
| `turath_search` | `q` (required), `page`, `book`, `author`, `category`, `sort`, `precision` | `count` + slim hits: `book_id`, `author_id`, page, vol, book/author names, ≤3 headings, 600-char snippet, human-openable `url` |
| `turath_page` | `book_id`, `pg` | Full page text + metadata (book, author, headings, volume) + human-openable `url` |
| `turath_book` | `book_id`, `headings_limit` (0–2000) | Edition metadata, volume/PDF index, table of contents + human-openable `url` |
| `turath_author` | `author_id` | Name + biography (2,000 chars) |
| `turath_status` | — | API reachability + cache stats (`entries`/`hits`/`misses`) |

Every tool returns a JSON envelope `{"ok": true, ...}` /
`{"ok": false, ...}` — raw errors are never leaked to the caller.
Responses are UTF-8 so Arabic renders correctly.

## Configuration

| Variable | Default | Description |
|---|---|---|
| `TURATH_API_BASE` | `https://api.turath.io/` | Upstream API base |
| `TURATH_SEARCH_TTL` | `300` (5 min) | Search cache TTL, seconds (or Go duration) |
| `TURATH_PAGE_TTL` | `3600` (1 h) | Page cache TTL |
| `TURATH_BOOK_TTL` | `86400` (24 h) | Book metadata TTL |
| `TURATH_AUTHOR_TTL` | `86400` (24 h) | Author TTL |
| `TURATH_SNIPPET_LEN` | `600` | Search snippet length, chars |
| `TURATH_APP_BASE` | `https://app.turath.io` | Web app base for human-openable `url` fields |
| `TURATH_HTTP_TIMEOUT` | `15s` | Per-request HTTP timeout, seconds or Go duration |

## Testing

```sh
go test ./...   # TTL cache, cached JSON client, deep-link URLs, timeout env
```

## Architecture

```
turath-mcp/
├── main.go       # stdio entrypoint
├── server.go     # 5 tools via official Go SDK, ok/error envelope
├── client.go     # one persistent http.Client + typed endpoint helpers
├── cache.go      # bounded in-memory TTL store (mutex-guarded)
├── benchmarks/
│   ├── bench.sh  # live cold-vs-cached benchmark over stdio
│   └── results.json
└── go.mod / go.sum
```

Design notes:

- One package-level `http.Client` (HTTP/2, 100/20 connection limits)
  shared by all tool calls; never one client per request.
- Cache key = endpoint path + sorted params; oldest 10% evicted at 4,096 entries.
- Serialized `meta` payloads are parsed once in the client; `<em>` highlight tags
  stripped, whitespace collapsed.
- Every book/page/hit carries a `url` field pointing at the human-readable web
  app (`TURATH_APP_BASE`, default `https://app.turath.io`): search hits link to
  `/book/{id}?page={pg}`, `turath_page` to `/book/{id}?page={pg}`, `turath_book`
  to `/book/{id}`. The `?page=` parameter was verified live against the app.
- The Go SDK marks every struct field required by default — optional tool args
  use pointers (`*int`) with `omitempty` so clients can send just `{"q": "..."}`.

## Limitations

- Not affiliated with turath.io — a community MCP wrapper over their public API.
- The corpus has gaps: some famous titles (al-Qazwini's *ʿAjāʾib
  al-Makhlūqāt* as full text, al-Damiri's *Ḥayāt al-Ḥayawān al-Kubrā*) exist
  only as citations and catalog entries, not full digital text.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). The most useful bug reports include
the query, the tool used, and the `turath_status` output.

## License

MIT — see [LICENSE](LICENSE).

## Acknowledgments

- [turath.io](https://app.turath.io) for the open API and the corpus.
- [ragaeeb/turath-sdk](https://github.com/ragaeeb/turath-sdk) — endpoint map,
  version number, and include flags taken from its source.
- [opin22/turath-mcp](https://github.com/opin22/turath-mcp) — prior TypeScript MCP.
- [modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) —
  official Go SDK (stdio transport + tool framework).
