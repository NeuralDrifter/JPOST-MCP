# Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
# SPDX-License-Identifier: MIT

"""Small synchronous MCP stdio client for the smoke commands."""

import json
import math
import os
import subprocess
import sys
import time


class MCPClient:
    def __init__(self, command, timeout=120, shutdown_timeout=10):
        if not all(math.isfinite(value) and value > 0 for value in (timeout, shutdown_timeout)):
            raise ValueError("timeouts must be finite and positive")
        if os.name == "nt" and sys.version_info < (3, 12):
            raise RuntimeError("The Windows smoke client requires Python 3.12 or newer.")
        self.timeout = timeout
        self.shutdown_timeout = shutdown_timeout
        self.stdout_buffer = bytearray()
        self.stderr_tail = bytearray()
        self.next_id = 0
        self.closed = False
        self.process = subprocess.Popen(
            command, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
            stderr=subprocess.PIPE, bufsize=0,
        )
        try:
            os.set_blocking(self.process.stdout.fileno(), False)
            os.set_blocking(self.process.stderr.fileno(), False)
        except OSError:
            self.process.kill()
            self.process.wait(timeout=shutdown_timeout)
            self.process.stdin.close()
            self.process.stdout.close()
            self.process.stderr.close()
            raise

    def __enter__(self):
        try:
            initialized = self.request("initialize", {
                "protocolVersion": "2025-03-26",
                "capabilities": {},
                "clientInfo": {"name": "jpost-standalone-smoke", "version": "1"},
            })
            self.server_info = initialized["serverInfo"]
            self._send({"jsonrpc": "2.0", "method": "notifications/initialized"})
            return self
        except BaseException:
            self.close()
            raise

    def __exit__(self, exc_type, exc, traceback):
        self.close()

    @property
    def returncode(self):
        return self.process.returncode

    def request(self, method, params=None):
        self.next_id += 1
        message = {"jsonrpc": "2.0", "id": self.next_id, "method": method}
        if params is not None:
            message["params"] = params
        self._send(message)
        response = self._wait_for(self.next_id)
        if "error" in response:
            raise RuntimeError(f"{method} failed: {response['error']}")
        if "result" not in response:
            raise RuntimeError(f"{method} response has no result")
        return response["result"]

    def call_tool(self, name, arguments):
        result = self.request("tools/call", {"name": name, "arguments": arguments})
        return json.loads(result["content"][0]["text"])

    def _send(self, message):
        pending = memoryview((json.dumps(message) + "\n").encode("utf-8"))
        while pending:
            written = self.process.stdin.write(pending)
            pending = pending[written:]

    @staticmethod
    def _read_pipe(stream):
        try:
            return os.read(stream.fileno(), 65536)
        except BlockingIOError:
            return None

    def _drain_stderr(self):
        chunk = self._read_pipe(self.process.stderr)
        if chunk:
            self.stderr_tail.extend(chunk)
            del self.stderr_tail[:-4096]

    def _next_line(self):
        line, separator, remaining = self.stdout_buffer.partition(b"\n")
        if not separator:
            return None
        self.stdout_buffer = bytearray(remaining)
        return line

    def _wait_for(self, request_id):
        deadline = time.monotonic() + self.timeout
        while True:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise TimeoutError(f"MCP request {request_id} timed out after {self.timeout}s")
            self._drain_stderr()
            line = self._next_line()
            if line is not None:
                message = self._decode_message(line)
                if message.get("id") == request_id:
                    return message
                continue
            chunk = self._read_pipe(self.process.stdout)
            if chunk == b"":
                diagnostic = self.stderr_tail.decode("utf-8", errors="replace")
                raise RuntimeError("server closed stdout; stderr: " + diagnostic)
            if chunk:
                self.stdout_buffer.extend(chunk)
            else:
                time.sleep(min(0.01, remaining))

    @staticmethod
    def _decode_message(line):
        try:
            message = json.loads(line)
        except (json.JSONDecodeError, UnicodeError) as error:
            raise RuntimeError("server returned invalid JSON") from error
        if not isinstance(message, dict):
            raise RuntimeError("server returned a JSON value instead of an MCP message")
        return message

    def close(self):
        if self.closed:
            return
        try:
            try:
                self.process.stdin.close()
            except BrokenPipeError:
                pass  # The server may have exited before stdin was closed.
            self._wait_for_exit()
        finally:
            self.process.stdout.close()
            self.process.stderr.close()
            self.closed = True

    def _wait_for_exit(self):
        deadline = time.monotonic() + self.shutdown_timeout
        while self.process.poll() is None and time.monotonic() < deadline:
            self._drain_stderr()
            self._read_pipe(self.process.stdout)
            time.sleep(0.01)
        if self.process.poll() is not None:
            return
        self.process.terminate()
        try:
            self.process.wait(timeout=self.shutdown_timeout)
        except subprocess.TimeoutExpired:
            self.process.kill()
            self.process.wait(timeout=self.shutdown_timeout)


def print_search(label, outcome):
    print(label, "count =", len(outcome["results"]), "| errors =", outcome.get("errors"))
    for job in outcome["results"][:3]:
        print("  -", job["title"], "@", job["company"], "|", job["location"])
