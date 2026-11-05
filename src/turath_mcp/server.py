"""turath-mcp — fast MCP access to the full turath.io corpus.

Tools:
  - turath_search  : search text across the corpus (book/author/category filters)
  - turath_page    : read one book page (book_id + page number)
  - turath_book    : book info + table of contents (book_id)
  - turath_author  : author biography (author_id)
  - turath_status  : API reachability + cache statistics

Speed: one persistent httpx.AsyncClient (HTTP/2 keepalive) + in-memory TTL
cache (search 5 min, pages 1 h, books/authors 24 h).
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

from turath_mcp import client as api

mcp = FastMCP("turath-mcp")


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
    """Search text across the whole turath.io corpus (classical Arabic/Islamic books).

    q: query string (Arabic works best, e.g. 'البخاري'). book/author/category:
    id filters (0 = all). page: result page (starts at 1). precision: 1 = stricter.
    Returns: total count + hits (book, author, page, volume, snippet).
    """
    q = (q or "").strip()
    if not q:
        return _json({"ok": False, "error": "empty q — provide a search query"})
    try:
        out = await api.api_search(q, page, book, author, category, sort, precision)
        return _json({"ok": True, "q": q, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_page(book_id: int, pg: int) -> str:
    """Read one book page: title, author, headings, volume, full text.

    book_id: book id (from turath_search). pg: page number.
    """
    if book_id <= 0 or pg <= 0:
        return _json({"ok": False, "error": "book_id and pg must be > 0"})
    try:
        out = await api.api_page(book_id, pg)
        if not out.get("text") and not out.get("book"):
            return _json({"ok": False, "error": f"page not found (book {book_id}, pg {pg})"})
        return _json({"ok": True, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_book(book_id: int, headings_limit: int = 100) -> str:
    """Book info + table of contents: edition metadata, heading count, volumes, PDFs.

    headings_limit: cap the heading list (0 = no headings, max 2000).
    """
    if book_id <= 0:
        return _json({"ok": False, "error": "book_id must be > 0"})
    try:
        out = await api.api_book(book_id, min(max(headings_limit, 0), 2000))
        return _json({"ok": True, "book_id": book_id, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_author(author_id: int) -> str:
    """Author biography: name, id, summary (2,000 chars by default).

    author_id: author id (from turath_search / book info).
    """
    if author_id <= 0:
        return _json({"ok": False, "error": "author_id must be > 0"})
    try:
        out = await api.api_author(author_id)
        if not out.get("name") and not out.get("biography"):
            return _json({"ok": False, "error": f"author {author_id} not found"})
        return _json({"ok": True, **out})
    except Exception as e:
        return _json({"ok": False, "error": f"{type(e).__name__}: {e}"})


@mcp.tool()
async def turath_status() -> str:
    """Health check: api.turath.io reachability + cache stats (hits/misses/entries)."""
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
