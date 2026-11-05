"""Entrypoint `turath-mcp`.

Default: stdio (untuk Hermes/agent lokal).
--http: streamable-HTTP di 127.0.0.1:$FASTMCP_PORT (publik via Caddy).
"""

import argparse
import os

from turath_mcp.server import mcp


def main() -> None:
    ap = argparse.ArgumentParser(prog="turath-mcp")
    ap.add_argument("--http", action="store_true", help="streamable-HTTP, bukan stdio")
    args = ap.parse_args()
    if args.http:
        # NOTE: FastMCP.__init__ meneruskan port=8000 eksplisit, jadi env
        # FASTMCP_PORT diabaikan — set manual dari env di sini.
        mcp.settings.port = int(os.getenv("FASTMCP_PORT", "7811"))
        mcp.run(transport="streamable-http")
    else:
        mcp.run()


if __name__ == "__main__":
    main()
