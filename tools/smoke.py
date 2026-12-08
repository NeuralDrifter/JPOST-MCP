# Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
# SPDX-License-Identifier: MIT

"""Check MCP setup and optionally run one small Adzuna search.

Usage: python tools/smoke.py <path-to-exe> [--no-live] [--timeout 120]
JPOST_VENV_DIR may point at an existing JobSpy venv.
"""

import argparse
import json

from mcp_client import MCPClient, print_search


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exe", help="Path to the jpost-standalone executable.")
    parser.add_argument("--no-live", action="store_true", help="Skip the Adzuna search.")
    parser.add_argument("--timeout", type=float, default=120, help="Response deadline in seconds.")
    args = parser.parse_args(argv)

    with MCPClient([args.exe], timeout=args.timeout) as client:
        print("server:", client.server_info)
        tools = client.request("tools/list")["tools"]
        print("tools:", [tool["name"] for tool in tools])
        print("check_setup:", json.dumps(client.call_tool("check_setup", {}), indent=2))
        if not args.no_live:
            outcome = client.call_tool("search_adzuna", {
                "term": "software developer",
                "location": "Des Moines, IA",
                "results": 3,
            })
            print_search("search_adzuna:", outcome)
    print("exit code:", client.returncode)


if __name__ == "__main__":
    main()
