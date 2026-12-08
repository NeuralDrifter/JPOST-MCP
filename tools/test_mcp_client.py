import contextlib
import errno
import io
import os
import signal
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest

from mcp_client import MCPClient


FIXTURE = Path(__file__).parent / "tests" / "fake_mcp_server.py"


class MCPClientTests(unittest.TestCase):
    def test_deadlines_must_be_finite_and_positive(self):
        for value in [0, -1, float("nan"), float("inf")]:
            for argument in ["timeout", "shutdown_timeout"]:
                with self.subTest(value=value, argument=argument), self.assertRaises(ValueError):
                    MCPClient(["must-not-start"], **{argument: value})

    def client(self, mode="normal", timeout=2):
        return MCPClient(
            [sys.executable, "-u", str(FIXTURE), mode],
            timeout=timeout,
            shutdown_timeout=0.2,
        )

    def assert_closed(self, client):
        self.assertIsNotNone(client.process.poll())
        self.assertTrue(client.process.stdin.closed)
        self.assertTrue(client.process.stdout.closed)
        self.assertTrue(client.process.stderr.closed)

    def test_handshake_and_requests_ignore_unrelated_messages(self):
        client = self.client()
        with client:
            self.assertEqual(client.server_info["name"], "fixture")
            self.assertEqual(client.request("tools/list")["tools"], [{"name": "fixture_search"}])
            result = client.call_tool("search_jobs", {"term": "developer"})
            self.assertEqual(result["results"][0]["title"], "Developer")
        self.assert_closed(client)
        self.assertEqual(client.returncode, 0)

    def test_stderr_is_drained_without_blocking_responses(self):
        client = self.client("stderr")
        with client:
            self.assertIn("tools", client.request("tools/list"))
        self.assert_closed(client)

    def test_rpc_error_is_reported_and_process_is_closed(self):
        client = self.client("rpc-error")
        with self.assertRaisesRegex(RuntimeError, "fixture invalid arguments"):
            with client:
                client.request("tools/list")
        self.assert_closed(client)

    def test_bad_json_and_eof_close_the_process_during_handshake(self):
        for mode, expected in [("malformed", "JSON"), ("eof", "closed stdout")]:
            with self.subTest(mode=mode):
                client = self.client(mode)
                with self.assertRaisesRegex(RuntimeError, expected):
                    with client:
                        self.fail("handshake should fail")
                self.assert_closed(client)

    def test_response_deadline_includes_unrelated_notifications(self):
        for mode in ["hang", "notifications"]:
            with self.subTest(mode=mode):
                client = self.client(mode, timeout=0.3)
                started = time.monotonic()
                with self.assertRaises(TimeoutError):
                    with client:
                        self.fail("handshake should time out")
                self.assertLess(time.monotonic() - started, 3)
                self.assert_closed(client)

    def test_tool_response_deadline_closes_process(self):
        client = self.client("hang-call", timeout=0.5)
        with self.assertRaises(TimeoutError):
            with client:
                client.request("tools/list")
        self.assert_closed(client)

    def test_exception_in_context_closes_process(self):
        client = self.client()
        with self.assertRaisesRegex(ValueError, "fixture failure"):
            with client:
                raise ValueError("fixture failure")
        self.assert_closed(client)

    def test_close_stops_server_that_ignores_eof(self):
        client = self.client("ignore-eof")
        with client:
            self.assertEqual(client.server_info["name"], "fixture")
        self.assert_closed(client)
        client.close()  # Repeated cleanup must also be safe.

    def test_cleanup_does_not_wait_for_inherited_pipe_handles(self):
        with tempfile.TemporaryDirectory() as directory:
            pid_file = Path(directory) / "child-pid"
            client = MCPClient(
                [sys.executable, "-u", str(FIXTURE), "inherited-pipes", str(pid_file)],
                timeout=0.2, shutdown_timeout=0.1,
            )
            started = time.monotonic()
            try:
                with self.assertRaises(TimeoutError):
                    with client:
                        self.fail("fixture should never answer initialize")
                self.assertLess(time.monotonic() - started, 1.5)
            finally:
                if pid_file.exists():
                    try:
                        os.kill(int(pid_file.read_text()), signal.SIGTERM)
                    except OSError as error:
                        if error.errno != errno.ESRCH and getattr(error, "winerror", None) != 87:
                            raise
            self.assert_closed(client)


class SmokeCommandTests(unittest.TestCase):
    def setUp(self):
        from unittest.mock import patch

        settings = tempfile.TemporaryDirectory()
        self.addCleanup(settings.cleanup)
        environment = patch.dict(os.environ, {
            "JOBTRACK_DATA_DIR": settings.name,
            "JPOST_PYTHON": str(Path(settings.name) / "missing-python.exe"),
        })
        environment.start()
        self.addCleanup(environment.stop)

    def test_both_commands_accept_an_executable_path(self):
        for script in ["smoke.py", "jobspy_smoke.py"]:
            with self.subTest(script=script):
                result = subprocess.run(
                    [sys.executable, str(Path(__file__).parent / script), "--help"],
                    capture_output=True, text=True, timeout=5,
                )
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn("exe", result.stdout)

    def test_commands_use_shared_client(self):
        # Use the real subprocess transport against the fixture, bypassing only
        # executable selection because this fixture is Python rather than an exe.
        import smoke
        import jobspy_smoke
        from unittest.mock import patch

        for module, arguments, expected in [
            (smoke, ["fixture", "--no-live"], "check_setup:"),
            (smoke, ["fixture"], "search_adzuna:"),
            (jobspy_smoke, ["fixture"], "search_jobspy(indeed):"),
        ]:
            with self.subTest(arguments=arguments, module=module.__name__):
                clients = []

                def fixture_client(command, **kwargs):
                    client = MCPClient([sys.executable, "-u", str(FIXTURE), "normal"], **kwargs)
                    clients.append(client)
                    return client

                output = io.StringIO()
                with patch.object(module, "MCPClient", fixture_client), contextlib.redirect_stdout(output):
                    module.main(arguments)
                self.assertIn(expected, output.getvalue())
                self.assertIn("exit code: 0", output.getvalue())
                self.assertTrue(all(client.returncode == 0 for client in clients))


if __name__ == "__main__":
    unittest.main()
