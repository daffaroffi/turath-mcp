# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Removed

- Public standalone hosting: systemd unit, Caddy route, `--http` transport
  flag, and the public-endpoint benchmark. The server is stdio-only.

## [0.1.0] - 2026-11-05

### Added

- Five MCP tools over the turath.io public API (v3): `turath_search`,
  `turath_page`, `turath_book`, `turath_author`, `turath_status`.
- Persistent HTTP/2 client (keepalive, connection pooling) shared by all calls.
- Per-endpoint in-memory TTL cache: search 5 min, pages 1 h, books/authors 24 h.
- Slim search payloads: ids, page/vol, names, ≤3 headings, 600-char snippet.
- Live benchmark suite (`benchmarks/bench.py`): cold-vs-cached client numbers.
- English documentation: README, CHANGELOG, CONTRIBUTING.
