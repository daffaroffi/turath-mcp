# Changelog

Semua perubahan penting proyek ini dicatat di file ini.

Format mengikuti [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
dan proyek ini memakai [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0] - 2026-11-05

### Ditambahkan

- Lima tools MCP di atas API publik turath.io (v3): `turath_search`,
  `turath_page`, `turath_book`, `turath_author`, `turath_status`.
- Satu HTTP client persisten (HTTP/2, keepalive, connection pooling)
  dipakai bersama semua panggilan.
- Cache TTL in-memory per endpoint: search 5 menit, halaman 1 jam,
  kitab/penulis 24 jam.
- Payload pencarian ramping: id, halaman/jilid, nama, ≤3 heading,
  cuplikan 600 karakter.
- Dua transport: stdio (default, untuk agent lokal) dan `--http`
  streamable-HTTP.
- Endpoint publik `https://utusu.my.id/turath/mcp`
  (resep systemd + Caddy ada di README).
- Suite benchmark live (`benchmarks/bench.py`): angka dingin-vs-cache
  di level client plus waktu `tools/call` end-to-end via endpoint publik.
