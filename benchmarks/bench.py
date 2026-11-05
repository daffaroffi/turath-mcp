"""Benchmarks for turath-mcp: client-layer (cold vs cached) + public HTTP endpoint.

Usage:
    uv run python benchmarks/bench.py [--query QUERY] [--json-out PATH]

Measures real wall-clock latency against the live turath.io API and the
public streamable-HTTP endpoint. Writes a JSON report and prints a
Markdown table. No mocks — numbers reflect actual network conditions.
"""

import argparse
import asyncio
import json
import os
import statistics
import sys
import time
import urllib.request

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))

PUBLIC_URL = os.getenv("TURATH_PUBLIC_URL", "https://utusu.my.id/turath/mcp")
HEADERS = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
           "User-Agent": "turath-mcp-bench/0.1.0"}


def _post(url: str, payload: dict, extra_headers: dict | None = None, timeout: int = 30) -> tuple[str, dict]:
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode(),
        headers={**HEADERS, **(extra_headers or {})},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.headers.get("Mcp-Session-Id", ""), r.read().decode()


def _sse_json(body: str) -> dict:
    for line in body.splitlines():
        if line.startswith("data: "):
            return json.loads(line[6:])
    raise ValueError("no data: line in SSE response")


def bench_public_search(query: str, repeats: int = 3) -> dict:
    sid, init_body = _post(PUBLIC_URL, {
        "jsonrpc": "2.0", "id": 1, "method": "initialize",
        "params": {"protocolVersion": "2024-11-05", "capabilities": {},
                   "clientInfo": {"name": "bench", "version": "1"}}})
    _post(PUBLIC_URL, {"jsonrpc": "2.0", "method": "notifications/initialized"},
          {"Mcp-Session-Id": sid})
    call = {"jsonrpc": "2.0", "id": 4, "method": "tools/call",
            "params": {"name": "turath_search", "arguments": {"q": query}}}
    lat, sizes = [], []
    for _ in range(repeats):
        t = time.perf_counter()
        _, body = _post(PUBLIC_URL, call, {"Mcp-Session-Id": sid}, timeout=60)
        lat.append((time.perf_counter() - t) * 1000)
        sizes.append(len(body.encode()))
    result = _sse_json(body)["result"]["content"][0]["text"]
    count = json.loads(result).get("count")
    return {"endpoint": PUBLIC_URL, "tool": "turath_search",
            "latency_ms": [round(x, 1) for x in lat],
            "median_ms": round(statistics.median(lat), 1),
            "response_bytes": sizes[-1], "count": count}


async def bench_client(query: str, repeats_cached: int = 5) -> dict:
    from turath_mcp import client as api

    out: dict = {}
    t = time.perf_counter()
    r = await api.api_search(query)
    out["search_cold_ms"] = round((time.perf_counter() - t) * 1000, 1)
    out["search_count"] = r["count"]
    out["search_hits"] = len(r["results"])
    out["search_hit_bytes"] = len(json.dumps(r["results"][0], ensure_ascii=False).encode())

    t = time.perf_counter()
    for _ in range(repeats_cached):
        await api.api_search(query)
    out["search_cached_ms"] = round((time.perf_counter() - t) * 1000 / repeats_cached, 2)

    hit = r["results"][0]
    t = time.perf_counter()
    p = await api.api_page(hit["book_id"], hit["page"] or 1)
    out["page_cold_ms"] = round((time.perf_counter() - t) * 1000, 1)
    out["page_text_chars"] = len(p.get("text", ""))
    t = time.perf_counter()
    await api.api_page(hit["book_id"], hit["page"] or 1)
    out["page_cached_ms"] = round((time.perf_counter() - t) * 1000, 2)

    t = time.perf_counter()
    b = await api.api_book(hit["book_id"], 5)
    out["book_cold_ms"] = round((time.perf_counter() - t) * 1000, 1)
    out["book_headings"] = b["stats"]["headings"]

    t = time.perf_counter()
    a = await api.api_author(hit["author_id"])
    out["author_cold_ms"] = round((time.perf_counter() - t) * 1000, 1)
    out["author_name"] = a.get("name")
    out["cache"] = api.cache.stats()
    return out


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--query", default="البخاري")
    ap.add_argument("--json-out", default="benchmarks/results.json")
    args = ap.parse_args()

    client = await bench_client(args.query)
    try:
        public = bench_public_search(args.query)
    except Exception as e:  # public endpoint optional
        public = {"endpoint": PUBLIC_URL, "error": f"{type(e).__name__}: {e}"}

    report = {"query": args.query, "client": client, "public": public}
    with open(args.json_out, "w") as f:
        json.dump(report, f, ensure_ascii=False, indent=2)

    c = client
    print(f"\n## Benchmark — query `{args.query}`\n")
    print("| Operation | Cold | Cached | Notes |")
    print("|---|---|---|---|")
    print(f"| search | {c['search_cold_ms']} ms | {c['search_cached_ms']} ms | "
          f"{c['search_count']:,} hits, first-hit payload {c['search_hit_bytes']} B |")
    print(f"| page | {c['page_cold_ms']} ms | {c['page_cached_ms']} ms | "
          f"full text {c['page_text_chars']:,} chars |")
    print(f"| book info | {c['book_cold_ms']} ms | 24 h TTL | {c['book_headings']:,} headings |")
    print(f"| author | {c['author_cold_ms']} ms | 24 h TTL | {c['author_name']} |")
    if "median_ms" in public:
        p = public
        print(f"| public HTTP tools/call | {p['median_ms']} ms median {p['latency_ms']} | "
              f"via Caddy, {p['response_bytes']:,} B |")
    else:
        print(f"| public HTTP | n/a | n/a | {public.get('error')} |")
    print(f"\nFull report: `{args.json_out}`")


if __name__ == "__main__":
    asyncio.run(main())
