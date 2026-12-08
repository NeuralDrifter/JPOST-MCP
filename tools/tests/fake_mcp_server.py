"""Local protocol fixture; never contacts providers or reads settings."""

import json
from pathlib import Path
import subprocess
import sys
import time


mode = sys.argv[1]
for line in sys.stdin:
    message = json.loads(line)
    if "id" not in message:
        continue
    method = message["method"]
    if mode == "inherited-pipes":
        child = subprocess.Popen(
            [sys.executable, "-c", "import time; time.sleep(3)"],
            stdout=sys.stdout, stderr=sys.stderr,
        )
        Path(sys.argv[2]).write_text(str(child.pid))
        break
    if mode == "hang" or (mode == "hang-call" and method != "initialize"):
        time.sleep(60)
    if mode == "notifications":
        while True:
            print(json.dumps({"jsonrpc": "2.0", "method": "notifications/progress"}), flush=True)
            time.sleep(0.01)
    if mode == "malformed":
        print("not JSON", flush=True)
        continue
    if mode == "eof":
        print("fixture stopped", file=sys.stderr, flush=True)
        break
    if mode == "stderr":
        for _ in range(3000):
            print("fixture diagnostic " + "x" * 100, file=sys.stderr)
        sys.stderr.flush()
    if mode == "rpc-error" and method != "initialize":
        response = {"error": {"code": -32602, "message": "fixture invalid arguments"}}
    elif method == "initialize":
        response = {"result": {"serverInfo": {"name": "fixture", "version": "1"}}}
    elif method == "tools/list":
        response = {"result": {"tools": [{"name": "fixture_search"}]}}
    else:
        name = message["params"]["name"]
        if name == "check_setup":
            payload = {"adzuna_credentials": "absent"}
        else:
            payload = {"results": [{"title": "Developer", "company": "Fixture", "location": "Iowa"}]}
        response = {"result": {"content": [{"type": "text", "text": json.dumps(payload)}]}}
    print(json.dumps({"jsonrpc": "2.0", "method": "notifications/progress"}), flush=True)
    print(json.dumps({"jsonrpc": "2.0", "id": message["id"] + 100, "result": {}}), flush=True)
    print(json.dumps({"jsonrpc": "2.0", "id": message["id"], **response}), flush=True)
    if mode == "ignore-eof":
        time.sleep(60)
