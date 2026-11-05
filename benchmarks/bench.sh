#!/bin/bash
# Live benchmark for turath-mcp (Go) over stdio.
# Usage: ./benchmarks/bench.sh [--query QUERY] [--bin PATH] [--json-out PATH]
# Measures real wall-clock latency: startup + per-tool cold vs cached.
# Writes JSON report, prints a Markdown table. No mocks.
set -euo pipefail
cd "$(dirname "$0")/.."

QUERY="الغول"
BIN="./turath-mcp"
JSON_OUT="benchmarks/results.json"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --query) QUERY="$2"; shift 2;;
    --bin) BIN="$2"; shift 2;;
    --json-out) JSON_OUT="$2"; shift 2;;
    *) echo "unknown arg: $1" >&2; exit 1;;
  esac
done

if [[ ! -x "$BIN" ]]; then
  echo "building $BIN ..."
  go build -o "$BIN" .
fi

python3 - "$BIN" "$QUERY" "$JSON_OUT" <<'PYEOF'
import json
import select
import subprocess
import sys
import time

BIN, QUERY, JSON_OUT = sys.argv[1], sys.argv[2], sys.argv[3]

proc = subprocess.Popen(
    [BIN],
    stdin=subprocess.PIPE,
    stdout=subprocess.PIPE,
    stderr=subprocess.DEVNULL,
    text=True,
    bufsize=1,
)

def read_response(want_id, timeout=30):
    fd = proc.stdout.fileno()
    buf = ""
    deadline = time.time() + timeout
    while time.time() < deadline:
        r, _, _ = select.select([fd], [], [], 2.0)
        if not r:
            continue
        chunk = proc.stdout.readline()
        if not chunk:
            continue
        chunk = chunk.strip()
        if not chunk:
            continue
        try:
            d = json.loads(chunk)
        except json.JSONDecodeError:
            continue
        if d.get("id") == want_id:
            return d
    raise TimeoutError(f"no response for id {want_id}")

def call(mid, method, params, timeout=30):
    req = {"jsonrpc": "2.0", "id": mid, "method": method}
    if params is not None:
        req["params"] = params
    t0 = time.perf_counter()
    proc.stdin.write(json.dumps(req, ensure_ascii=False) + "\n")
    proc.stdin.flush()
    d = read_response(mid, timeout)
    dt_ms = (time.perf_counter() - t0) * 1000
    return dt_ms, d.get("result", {})

def notify(method):
    proc.stdin.write(json.dumps({"jsonrpc": "2.0", "method": method}) + "\n")
    proc.stdin.flush()

def tool_text(result):
    content = result.get("content", [{}])
    return json.loads(content[0].get("text", "{}"))

next_id = 1
def tool(name, args, timeout=30):
    global next_id
    next_id += 1
    ms, res = call(next_id, "tools/call",
                   {"name": name, "arguments": args}, timeout)
    return ms, tool_text(res)

# --- startup: spawn -> initialize roundtrip ---
t0 = time.perf_counter()
next_id = 1
ms_init, _ = call(1, "initialize", {
    "protocolVersion": "2024-11-05",
    "capabilities": {},
    "clientInfo": {"name": "bench", "version": "1"},
})
startup_ms = (time.perf_counter() - t0) * 1000
notify("notifications/initialized")

# --- search: cold then cached average (3 repeats) ---
search_cold_ms, s = tool("turath_search", {"q": QUERY}, timeout=60)
count = s.get("count", 0)
hits = s.get("results", [])
hit_bytes = len(json.dumps(hits[0], ensure_ascii=False).encode()) if hits else 0
search_url = (hits[0].get("url", "") if hits else "")
assert search_url.startswith("https://app.turath.io/book/"), f"bad search url: {search_url}"
cached = []
for _ in range(3):
    ms, _ = tool("turath_search", {"q": QUERY}, timeout=60)
    cached.append(ms)
search_cached_ms = sum(cached) / len(cached)

# --- page: use first hit; cold then cached ---
first = hits[0] if hits else {}
book_id = first.get("book_id", 150964) or 150964
pg_raw = first.get("page", 22) or 22
pg = pg_raw if isinstance(pg_raw, int) and pg_raw > 0 else 22
page_cold_ms, p = tool("turath_page", {"book_id": book_id, "pg": pg}, timeout=60)
page_chars = len(p.get("text", ""))
page_url = p.get("url", "")
assert page_url == f"https://app.turath.io/book/{book_id}?page={pg}", f"bad page url: {page_url}"
page_cached_ms, _ = tool("turath_page", {"book_id": book_id, "pg": pg}, timeout=60)

# --- book info (cold; 24 h TTL) ---
book_cold_ms, b = tool("turath_book", {"book_id": book_id}, timeout=60)
stats = b.get("stats", {}) if isinstance(b.get("stats"), dict) else {}
headings = stats.get("headings", 0)
book_url = b.get("url", "")
assert book_url == f"https://app.turath.io/book/{book_id}", f"bad book url: {book_url}"

# --- author (cold; 24 h TTL) ---
author_id = first.get("author_id", 0) or 0
if author_id > 0:
    author_cold_ms, a = tool("turath_author", {"author_id": author_id}, timeout=60)
    author_name = a.get("name", "")
else:
    author_cold_ms, author_name = 0.0, ""

# --- cache stats via status ---
_, st = tool("turath_status", {}, timeout=60)
cache = st.get("cache", {})

proc.stdin.close()
try:
    proc.wait(timeout=5)
except subprocess.TimeoutExpired:
    proc.kill()

report = {
    "binary": BIN,
    "query": QUERY,
    "startup_ms": round(startup_ms, 1),
    "search": {
        "count": count,
        "hits": len(hits),
        "cold_ms": round(search_cold_ms, 1),
        "cached_ms": round(search_cached_ms, 2),
        "hit_bytes": hit_bytes,
        "sample_url": search_url,
    },
    "page": {
        "book_id": book_id,
        "pg": pg,
        "cold_ms": round(page_cold_ms, 1),
        "cached_ms": round(page_cached_ms, 2),
        "chars": page_chars,
        "url": page_url,
    },
    "book": {"book_id": book_id, "cold_ms": round(book_cold_ms, 1), "headings": headings, "url": book_url},
    "author": {"author_id": author_id, "cold_ms": round(author_cold_ms, 1), "name": author_name},
    "cache": cache,
}

with open(JSON_OUT, "w") as f:
    json.dump(report, f, ensure_ascii=False, indent=2)

s, p, bk, au = report["search"], report["page"], report["book"], report["author"]
print(f"\n## Benchmark (Go) — query `{QUERY}`\n")
print("| Operation | Cold | Cached | Notes |")
print("|---|---|---|---|")
print(f"| startup | {report['startup_ms']} ms | — | spawn + initialize roundtrip |")
print(f"| search | {s['cold_ms']} ms | {s['cached_ms']} ms | {s['count']:,} hits, first-hit payload {s['hit_bytes']} B |")
print(f"| search url | `{s.get('sample_url')}` | | assert prefix ok |")
print(f"| page | {p['cold_ms']} ms | {p['cached_ms']} ms | full text {p['chars']:,} chars |")
print(f"| page url | `{p.get('url')}` | | assert exact ok |")
print(f"| book info | {bk['cold_ms']} ms | 24 h TTL | {bk['headings']:,} headings |")
print(f"| author | {au['cold_ms']} ms | 24 h TTL | {au['name']} |")
print(f"| cache | entries={cache.get('entries')} hits={cache.get('hits')} misses={cache.get('misses')} | | process totals |")
print(f"\nFull report: `{JSON_OUT}`")
PYEOF
