"""Benchmarks for turath-mcp: client-layer cold vs cached latency.

Usage:
    uv run python benchmarks/bench.py [--query QUERY] [--json-out PATH]

Measures real wall-clock latency against the live turath.io API.
Writes a JSON report and prints a Markdown table. No mocks —
numbers reflect actual network conditions.
"""

import argparse
import asyncio
import json
import os
import sys
import time

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))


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

    report = {"query": args.query, "client": client}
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
    print(f"\nFull report: `{args.json_out}`")


if __name__ == "__main__":
    asyncio.run(main())
