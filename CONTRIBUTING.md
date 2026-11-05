# Contributing to turath-mcp

## Setup

```bash
go build -o turath-mcp .
./benchmarks/bench.sh   # verify against the live API
```

Requires Go ≥ 1.22 and network access to `api.turath.io`.

## Bug reports

Include: the tool + arguments used, the `{"ok": false, ...}` error text,
and the output of `turath_status` (cache stats + reachability).

## Pull requests

- One concern per PR; keep search payloads slim (no full text in `turath_search`).
- New env knobs need a row in the README configuration table.
- Endpoint behavior changes need a `./benchmarks/bench.sh` run attached.
- Update `CHANGELOG.md` under a new `Unreleased` section.
