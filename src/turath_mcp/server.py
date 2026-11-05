"""MCP server turath-mcp — akses super-cepat ke seluruh konten turath.io.

Tools:
  - turath_search  : cari teks di seluruh korpus (filter kitab/penulis/kategori)
  - turath_page    : baca satu halaman kitab (book_id + nomor halaman)
  - turath_book    : info + daftar isi kitab (book_id)
  - turath_author  : biografi penulis (author_id)
  - turath_status  : cek koneksi API + statistik cache

Kecepatan: satu httpx.AsyncClient persisten (HTTP/2 keepalive) + cache TTL
in-memory (search 5 mnt, halaman 1 jam, kitab/penulis 24 jam).
"""

import io
import json
import sys

for _s in (sys.stdout, sys.stderr):
    try:
        _s.reconfigure(encoding="utf-8")  # type: ignore[attr-defined]
    except (AttributeError, io.UnsupportedOperation):
        pass

from mcp.server.fastmcp import FastMCP
from mcp.server.transport_security import TransportSecuritySettings

from turath_mcp import client as api

# Proteksi DNS-rebinding dimatikan: server hanya listen di 127.0.0.1 dan
# diakses lewat Caddy reverse proxy (Host: utusu.my.id) — kalau dibiarkan
# aktif, FastMCP menolak Host selain localhost.
mcp = FastMCP(
    "turath-mcp",
    transport_security=TransportSecuritySettings(enable_dns_rebinding_protection=False),
)


def _json(data) -> str:
    return json.dumps(data, ensure_ascii=False, indent=2)


@mcp.tool()
async def turath_search(
    q: str,
    page: int = 1,
    book: int = 0,
    author: int = 0,
    category: int = 0,
    sort: str = "",
    precision: int = 0,
) -> str:
    """Cari teks di seluruh korpus turath.io (ratusan ribu kitab klasik Arab/Islam).

    q: kata kunci (Arab paling pas, mis. 'البخاري'). book/author/category: filter
    id (0 = semua). page: halaman hasil (mulai 1). precision: 1 = lebih presisi.
    Return: total count + daftar hit (kitab, penulis, halaman, jilid, cuplikan).
    """
    q = (q or "").strip()
    if not q:
        return _json({"ok": False, "error": "q kosong — isi kata kunci pencarian"})
    try:
        out = await api.api_search(q, page, book, author, category, sort, precision)
        return _json({"ok": True, "q": q, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_page(book_id: int, pg: int) -> str:
    """Baca satu halaman kitab: judul kitab, penulis, heading, jilid, teks penuh.

    book_id: id kitab (dari turath_search). pg: nomor halaman.
    """
    if book_id <= 0 or pg <= 0:
        return _json({"ok": False, "error": "book_id dan pg harus > 0"})
    try:
        out = await api.api_page(book_id, pg)
        if not out.get("text") and not out.get("book"):
            return _json({"ok": False, "error": f"halaman tidak ditemukan (book {book_id}, pg {pg})"})
        return _json({"ok": True, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_book(book_id: int, headings_limit: int = 100) -> str:
    """Info kitab + daftar isi: metadata edisi, jumlah heading, daftar volume, PDF.

    headings_limit: batasi daftar heading (0 = tanpa heading, maks 2000).
    """
    if book_id <= 0:
        return _json({"ok": False, "error": "book_id harus > 0"})
    try:
        out = await api.api_book(book_id, min(max(headings_limit, 0), 2000))
        return _json({"ok": True, "book_id": book_id, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_author(author_id: int) -> str:
    """Biografi penulis: nama, id, ringkasan biografi (maks 2000 char default).

    author_id: id penulis (dari turath_search / info kitab).
    """
    if author_id <= 0:
        return _json({"ok": False, "error": "author_id harus > 0"})
    try:
        out = await api.api_author(author_id)
        if not out.get("name") and not out.get("biography"):
            return _json({"ok": False, "error": f"penulis {author_id} tidak ditemukan"})
        return _json({"ok": True, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_status() -> str:
    """Cek status: koneksi ke api.turath.io + statistik cache (hits/misses/entri)."""
    try:
        r = await api.get_client().get("search", params={"q": "test", "ver": api.VER})
        reachable = {"reachable": True, "status_code": r.status_code}
    except Exception as e:
        reachable = {"reachable": False, "error": f"{type(e).__name__}: {e}"}
    return _json(
        {
            "api_base": api.API_BASE,
            "cache": api.cache.stats(),
            **reachable,
        }
    )
