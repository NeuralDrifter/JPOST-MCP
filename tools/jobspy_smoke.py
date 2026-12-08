# Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
# SPDX-License-Identifier: MIT

"""Run one small live Indeed search over MCP stdio.

Usage: python tools/jobspy_smoke.py <path-to-exe> [--timeout 120]
JPOST_VENV_DIR may point at an existing JobSpy venv.
"""

import argparse

from mcp_client import MCPClient, print_search


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exe", help="Path to the jpost-standalone executable.")
    parser.add_argument("--timeout", type=float, default=120, help="Response deadline in seconds.")
    args = parser.parse_args(argv)

    with MCPClient([args.exe], timeout=args.timeout) as client:
        outcome = client.call_tool("search_jobspy", {
            "site": "indeed",
            "term": "software developer",
            "location": "Des Moines, IA",
            "results": 3,
        })
        print_search("search_jobspy(indeed):", outcome)
    print("exit code:", client.returncode)


if __name__ == "__main__":
    main()
