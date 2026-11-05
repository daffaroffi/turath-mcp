"""Persistent HTTP client + turath.io API helpers.

One httpx.AsyncClient is reused for every request (HTTP/2 + keepalive),
so there is no handshake/TLS setup per tool call.
"""

import json
import os
import re

import httpx

API_BASE = os.getenv("TURATH_API_BASE", "https://api.turath.io/").rstrip("/") + "/"
VER = 3

SEARCH_TTL = int(os.getenv("TURATH_SEARCH_TTL", "300"))      # search results: 5 min
PAGE_TTL = int(os.getenv("TURATH_PAGE_TTL", "3600"))          # pages: 1 hour
BOOK_TTL = int(os.getenv("TURATH_BOOK_TTL", "86400"))         # book metadata: 24 h
AUTHOR_TTL = int(os.getenv("TURATH_AUTHOR_TTL", "86400"))     # authors: 24 h
SNIPPET_LEN = int(os.getenv("TURATH_SNIPPET_LEN", "600"))

_EM = re.compile(r"</?em>")

from turath_mcp.cache import TTLCache

cache = TTLCache()

_client: httpx.AsyncClient | None = None


def get_client() -> httpx.AsyncClient:
    global _client
    if _client is None:
        _client = httpx.AsyncClient(
            base_url=API_BASE,
            http2=True,
            timeout=httpx.Timeout(15.0, connect=5.0),
            limits=httpx.Limits(max_connections=100, max_keepalive_connections=20),
            headers={"Accept": "application/json", "User-Agent": "turath-mcp/0.1.0"},
        )
    return _client


async def _get(path: str, params: dict, ttl: int):
    key = path + "?" + "&".join(f"{k}={v}" for k, v in sorted(params.items()))
    hit = cache.get(key)
    if hit is not None:
        return hit
    r = await get_client().get(path, params=params)
    r.raise_for_status()
    data = r.json()
    cache.set(key, data, ttl)
    return data


def _parse_meta(meta: object) -> dict:
    if isinstance(meta, dict):
        return meta
    try:
        return json.loads(meta or "{}")
    except (ValueError, TypeError):
        return {}


def _clean(text: str, limit: int = SNIPPET_LEN) -> str:
    text = _EM.sub("", text or "")
    text = " ".join(text.split())
    return text[:limit]


async def api_search(
    q: str,
    page: int = 1,
    book: int = 0,
    author: int = 0,
    category: int = 0,
    sort: str = "",
    precision: int = 0,
) -> dict:
    params: dict = {"q": q, "ver": VER}
    if page > 1:
        params["page"] = page
    if book > 0:
        params["book"] = book
    if author > 0:
        params["author"] = author
    if category > 0:
        params["cat_id"] = category
    if sort:
        params["sort"] = sort
    if precision > 0:
        params["precision"] = precision
    raw = await _get("search", params, SEARCH_TTL)
    hits = []
    for h in raw.get("data", []):
        meta = _parse_meta(h.get("meta"))
        hits.append(
            {
                "book_id": h.get("book_id"),
                "author_id": h.get("author_id"),
                "page": meta.get("page"),
                "vol": meta.get("vol"),
                "book": meta.get("book_name"),
                "author": meta.get("author_name"),
                "headings": (meta.get("headings") or [])[:3],
                "snippet": _clean(h.get("snip") or h.get("text") or ""),
            }
        )
    return {"count": raw.get("count", 0), "page": page, "results": hits}


async def api_page(book_id: int, pg: int) -> dict:
    raw = await _get("page", {"book_id": book_id, "pg": pg, "ver": VER}, PAGE_TTL)
    meta = _parse_meta(raw.get("meta"))
    return {
        "book_id": book_id,
        "page": meta.get("page", pg),
        "vol": meta.get("vol"),
        "book": meta.get("book_name"),
        "author": meta.get("author_name"),
        "headings": meta.get("headings") or [],
        "text": raw.get("text") or "",
    }


async def api_book(book_id: int, headings_limit: int = 100) -> dict:
    raw = await _get("book", {"id": book_id, "include": "indexes", "ver": VER}, BOOK_TTL)
    meta = raw.get("meta", {}) or {}
    idx = raw.get("indexes", {}) or {}
    headings = idx.get("headings") or []
    return {
        "meta": meta,
        "stats": {
            "headings": len(headings),
            "volumes": idx.get("volumes") or [],
            "pdfs": (idx.get("pdfs") or {}),
        },
        "headings": headings[: max(0, headings_limit)],
    }


async def api_author(author_id: int, bio_limit: int = 2000) -> dict:
    raw = await _get("author", {"id": author_id, "ver": VER}, AUTHOR_TTL)
    bio = raw.get("biography") or raw.get("info") or ""
    return {
        "id": raw.get("id", author_id),
        "name": raw.get("name"),
        "is_deleted": raw.get("is_deleted"),
        "biography": bio[:bio_limit],
        "biography_truncated": len(bio) > bio_limit,
    }
