# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Unit tests for the TTL cache, the cached JSON client, deep-link URLs and
  `TURATH_HTTP_TIMEOUT` parsing.
- `TURATH_HTTP_TIMEOUT` env to override the per-request HTTP timeout
  (default 15s).

### Changed

- Full rewrite in Go
  binary, ~25–55 ms startup vs ~3.4 s for Python (~100x faster start).
- Benchmark suite ported to `benchmarks/bench.sh` (live, over stdio):
  startup ~55 ms, search cold ~320 ms / cached ~11 ms end-to-end,
  page cold ~58 ms / cached ~8 ms (`الغول`, 5,016 hits).
- Human-openable deep links: `turath_search` hits carry
  `https://app.turath.io/book/{id}?page={pg}`, `turath_page` the same,
  `turath_book` `https://app.turath.io/book/{id}` (verified live against
  the web app; `?page=` maps to the API page number). New `TURATH_APP_BASE`
  env; benchmark asserts URL shape.
- Canonical binary at repo root (`/root/turath-mcp/turath-mcp`); `mcp.json`
  points there. Staging dir `/root/turath-mcp-go/` removed after move.
- Python implementation archived under `/root/turath-mcp-python/` (reference only).

### Removed

- Python codebase (`src/`, `pyproject.toml`, `uv.lock`, `benchmarks/bench.py`).
- Public standalone hosting: systemd unit, Caddy route, `--http` transport
  flag, and the public-endpoint benchmark. The server is stdio-only.

## [0.1.0] - 2026-11-05

### Added

- Five MCP tools over the turath.io public API (v3): `turath_search`,
  `turath_page`, `turath_book`, `turath_author`, `turath_status`.
- Persistent HTTP/2 client (keepalive, connection pooling) shared by all calls.
- Per-endpoint in-memory TTL cache: search 5 min, pages 1 h, books/authors 24 h.
- Slim search payloads: ids, page/vol, names, ≤3 headings, 600-char snippet.
- Live benchmark suite: cold-vs-cached client numbers.
- English documentation: README, CHANGELOG, CONTRIBUTING.
