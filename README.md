# turath-mcp

[![Python 3.10+](https://img.shields.io/badge/python-3.10%2B-blue.svg)](https://www.python.org/)
[![MCP](https://img.shields.io/badge/MCP-streamable--http%20%2B%20stdio-green.svg)](https://modelcontextprotocol.io/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Endpoint publik](https://img.shields.io/badge/endpoint-aktif-brightgreen.svg)](https://utusu.my.id/turath/mcp)

Server [Model Context Protocol](https://modelcontextprotocol.io/) yang cepat untuk
seluruh korpus [turath.io](https://app.turath.io) — ribuan kitab klasik Arab/Islam
yang bisa dicari dan dibaca lewat 5 tools.

Dibangun di atas API publik turath.io (`api.turath.io`, v3), dengan peta endpoint
dari [`turath-sdk`](https://github.com/ragaeeb/turath-sdk) karya Ragaeeb Haq.

## Kenapa cepat

| Teknik | Efek |
|---|---|
| Satu `httpx.AsyncClient` persisten (HTTP/2 + keepalive) | Tanpa handshake/TLS ulang tiap panggilan |
| Cache TTL in-memory per endpoint | Query berulang terjawab dalam ~1 ms |
| Payload pencarian ramping (349 B/hit, cuplikan 600 karakter) | Teks penuh hanya dimuat saat diminta via `turath_page` |

Hasil ukur langsung (live, `benchmarks/bench.py`, query `البخاري`, 869.201 hit):

| Operasi | Dingin | Cache | Keterangan |
|---|---|---|---|
| search | ~600 ms | ~1,5 ms | 20 hit ramping per halaman |
| page | ~60 ms | ~0,03 ms | teks penuh, ~1,7 rb karakter |
| info kitab | ~440 ms | TTL 24 jam | 17.045 heading terindeks |
| penulis | ~90 ms | TTL 24 jam | biografi hingga 2.000 karakter |
| `tools/call` via HTTPS publik | median ~234 ms | lewat cache server | via reverse proxy Caddy |

Reproduksi: `uv run python benchmarks/bench.py` (menulis `benchmarks/results.json`).

## Mulai cepat

### Opsi A — endpoint publik (tanpa install)

Client MCP apa pun yang mendukung streamable-HTTP:

```
https://utusu.my.id/turath/mcp
```

Alurnya: `initialize` → `notifications/initialized` → `tools/list` → `tools/call`,
dengan header `Mcp-Session-Id` dari respons initialize dan
`Accept: application/json, text/event-stream` di setiap request.

### Opsi B — lokal via stdio (Hermes / Claude Desktop)

```bash
git clone <repo-ini> && cd turath-mcp
uv sync
```

Entri `mcp.json` Hermes:

```json
{ "turath": { "type": "local",
  "command": ["uv", "--directory", "/root/turath-mcp", "run", "turath-mcp"],
  "enabled": true } }
```

Claude Desktop: `command` yang sama + `args: ["--directory", "<path>", "run", "turath-mcp"]`
dengan `uv` yang sudah ada di `PATH`.

## Tools

| Tool | Argumen | Hasil |
|---|---|---|
| `turath_search` | `q` (wajib), `page`, `book`, `author`, `category`, `sort`, `precision` | `count` + hit ramping: `book_id`, `author_id`, halaman, jilid, nama kitab/penulis, ≤3 heading, cuplikan 600 karakter |
| `turath_page` | `book_id`, `pg` | Teks penuh satu halaman + metadata (kitab, penulis, heading, jilid) |
| `turath_book` | `book_id`, `headings_limit` (0–2000) | Metadata edisi, indeks jilid/PDF, daftar isi |
| `turath_author` | `author_id` | Nama + biografi (2.000 karakter) |
| `turath_status` | — | Keterjangkauan API + statistik cache (`hits`/`misses`/`entries`) |

Semua tool mengembalikan envelope JSON `{"ok": true, ...}` /
`{"ok": false, "error": ...}` — tidak pernah melempar exception mentah ke pemanggil.
Respons memakai UTF-8 (`ensure_ascii=False`) agar teks Arab tampil benar.

## Konfigurasi

| Variabel | Default | Keterangan |
|---|---|---|
| `TURATH_API_BASE` | `https://api.turath.io/` | Basis API upstream |
| `TURATH_PUBLIC_URL` | `https://utusu.my.id/turath/mcp` | Endpoint publik (khusus benchmark) |
| `TURATH_SEARCH_TTL` | `300` (5 mnt) | TTL cache pencarian (detik) |
| `TURATH_PAGE_TTL` | `3600` (1 jam) | TTL cache halaman |
| `TURATH_BOOK_TTL` | `86400` (24 jam) | TTL metadata kitab |
| `TURATH_AUTHOR_TTL` | `86400` (24 jam) | TTL penulis |
| `TURATH_SNIPPET_LEN` | `600` | Panjang cuplikan pencarian (karakter) |
| `FASTMCP_PORT` | `7811` | Port mode HTTP (diset di kode sebelum `run()`) |

## Arsitektur

```
turath-mcp/
├── src/turath_mcp/
│   ├── server.py    # Tools FastMCP, envelope ok/error, stdio UTF-8
│   ├── client.py    # Satu httpx client persisten + helper per endpoint
│   ├── cache.py     # Penyimpanan TTL in-memory berbatas (statistik hit/miss)
│   └── __main__.py  # stdio (default) | --http streamable-HTTP
├── benchmarks/
│   ├── bench.py     # Benchmark live: dingin-vs-cache + endpoint publik
│   └── results.json # Hasil run terakhir
└── pyproject.toml
```

Catatan desain:

- Satu `httpx.AsyncClient` level modul (HTTP/2, batas koneksi 100/20)
  dipakai bersama semua tool; tidak pernah bikin client per request.
- Kunci cache = path endpoint + parameter terurut; 10% entri terlama dibuang
  saat mencapai 4.096 entri.
- String `meta` JSON di-parse sekali di client; tag highlight `<em>` dibuang,
  whitespace dirapatkan.
- Di balik reverse proxy, proteksi DNS-rebinding harus dimatikan:
  `TransportSecuritySettings(enable_dns_rebinding_protection=False)` —
  server hanya listen di `127.0.0.1`, Caddy yang jadi wajah publik.
- Port HTTP wajib diisi ke `mcp.settings.port` di kode sebelum `run()` —
  default konstruktor FastMCP (`8000`) mengabaikan env `FASTMCP_PORT` mentah.

## Deployment (acuan: VPS + Caddy + systemd)

```ini
# /etc/systemd/system/turath-mcp.service
Environment=FASTMCP_PORT=7811
ExecStart=/root/turath-mcp/.venv/bin/turath-mcp --http
```

```caddy
handle /turath/* {
    uri strip_prefix /turath
    reverse_proxy 127.0.0.1:7811
}
```

`streamable_http_path` dibiarkan default (`/mcp`) dan prefix di-strip di Caddy,
supaya lokal (`/mcp`) dan publik (`/turath/mcp`) bicara path yang sama.

## Batasan

- Bukan bagian resmi turath.io — ini wrapper MCP komunitas di atas API publik mereka.
- Korpusnya ada yang bolong: beberapa judul terkenal (mis. *ʿAjāʾib al-Makhlūqāt*
  karya al-Qazwini versi teks penuh, *Ḥayāt al-Ḥayawān al-Kubrā* karya ad-Damiri)
  hanya ada sebagai sitiran dan entri katalog, bukan teks digital penuh.

## Berkontribusi

Lihat [CONTRIBUTING.md](CONTRIBUTING.md). Laporan bug yang paling berguna
menyertakan query, tool yang dipakai, dan output `turath_status`.

## Lisensi

MIT — lihat [LICENSE](LICENSE).

## Terima kasih

- [turath.io](https://app.turath.io) atas API terbuka dan korpusnya.
- [ragaeeb/turath-sdk](https://github.com/ragaeeb/turath-sdk) — peta endpoint,
  nomor versi, dan flag include dirujuk dari source-nya.
- [opin22/turath-mcp](https://github.com/opin22/turath-mcp) — MCP terdahulu (TypeScript).
