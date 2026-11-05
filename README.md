# turath-mcp

[![Python 3.10+](https://img.shields.io/badge/python-3.10%2B-blue.svg)](https://www.python.org/)
[![MCP](https://img.shields.io/badge/MCP-stdio-green.svg)](https://modelcontextprotocol.io/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A fast [Model Context Protocol](https://modelcontextprotocol.io/) server for the
entire [turath.io](https://app.turath.io) corpus — thousands of classical
Arabic/Islamic books, searchable and readable through 5 tools.

Built on the public turath.io API (`api.turath.io`, v3), with the endpoint map
taken from [`turath-sdk`](https://github.com/ragaeeb/turath-sdk) by Ragaeeb Haq.

## Why fast

| Technique | Effect |
|---|---|
| One persistent `httpx.AsyncClient` (HTTP/2 + keepalive) | No handshake/TLS setup per call |
| Per-endpoint in-memory TTL cache | Repeat queries answer in ~1 ms |
| Slim search payloads (349 B/hit, 600-char snippets) | Full text loaded on demand via `turath_page` |

Measured live (`benchmarks/bench.py`, query `البخاري`, 869,201 hits):

| Operation | Cold | Cached | Notes |
|---|---|---|---|
| search | ~600 ms | ~1.5 ms | 20 slim hits per page |
| page | ~60 ms | ~0.03 ms | full text, ~1.7 K chars |
| book info | ~440 ms | 24 h TTL | 17,045 headings indexed |
| author | ~90 ms | 24 h TTL | biography up to 2,000 chars |

Reproduce: `uv run python benchmarks/bench.py` (writes `benchmarks/results.json`).

## Quick start

```bash
git clone <this-repo> && cd turath-mcp
uv sync
```

Hermes `mcp.json`:

```json
{ "turath": { "type": "local",
  "command": ["uv", "--directory", "/path/to/turath-mcp", "run", "turath-mcp"],
  "enabled": true } }
```

Claude Desktop: same `command` + `args: ["--directory", "<path>", "run", "turath-mcp"]`
with `uv` on `PATH`.

## Tools

| Tool | Arguments | Returns |
|---|---|---|
| `turath_search` | `q` (required), `page`, `book`, `author`, `category`, `sort`, `precision` | `count` + slim hits: `book_id`, `author_id`, page, vol, book/author names, ≤3 headings, 600-char snippet |
| `turath_page` | `book_id`, `pg` | Full page text + metadata (book, author, headings, volume) |
| `turath_book` | `book_id`, `headings_limit` (0–2000) | Edition metadata, volume/PDF index, table of contents |
| `turath_author` | `author_id` | Name + biography (2,000 chars) |
| `turath_status` | — | API reachability + cache stats (`hits`/`misses`/`entries`) |

Every tool returns a JSON envelope `{"ok": true, ...}` /
`{"ok": false, "error": ...}` — raw exceptions are never leaked to the caller.
Responses are UTF-8 (`ensure_ascii=False`) so Arabic renders correctly.

## Configuration

| Variable | Default | Description |
|---|---|---|
| `TURATH_API_BASE` | `https://api.turath.io/` | Upstream API base |
| `TURATH_SEARCH_TTL` | `300` (5 min) | Search cache TTL, seconds |
| `TURATH_PAGE_TTL` | `3600` (1 h) | Page cache TTL |
| `TURATH_BOOK_TTL` | `86400` (24 h) | Book metadata TTL |
| `TURATH_AUTHOR_TTL` | `86400` (24 h) | Author TTL |
| `TURATH_SNIPPET_LEN` | `600` | Search snippet length, chars |

## Architecture

```
turath-mcp/
├── src/turath_mcp/
│   ├── server.py    # FastMCP tools, ok/error envelope, UTF-8 stdio
│   ├── client.py    # one persistent httpx client + per-endpoint helpers
│   ├── cache.py     # bounded in-memory TTL store (hit/miss stats)
│   └── __main__.py  # stdio entrypoint
├── benchmarks/
│   ├── bench.py     # live cold-vs-cached benchmark
│   └── results.json # latest run (gitignored)
└── pyproject.toml
```

Design notes:

- One module-level `httpx.AsyncClient` (HTTP/2, 100/20 connection limits)
  shared by all tool calls; never one client per request.
- Cache key = endpoint path + sorted params; oldest 10% evicted at 4,096 entries.
- Serialized `meta` payloads are parsed once in the client; `<em>` highlight tags
  stripped, whitespace collapsed.

## Limitations

- Not affiliated with turath.io — a community MCP wrapper over their public API.
- The corpus has gaps: some famous titles (e.g. al-Qazwini's *ʿAjāʾib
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
