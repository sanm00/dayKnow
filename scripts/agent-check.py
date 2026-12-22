"""Exercise DayKnow in a disposable home with synthetic notes and no model calls."""
import argparse
import json
import os
from pathlib import Path
import pty
import select
import signal
import subprocess
import tempfile
from contextlib import contextmanager

ROOT = Path(__file__).resolve().parents[1]
DK = str(ROOT / "bin/dk")


def run(*args):
    return subprocess.check_output(args, cwd=home, env=env, timeout=30, text=True)


def rpc(proc, method, params, ident=1):
    message = dict(jsonrpc="2.0", method=method, params=params)
    if ident is not None:
        message["id"] = ident
    print(json.dumps(message), file=proc.stdin, flush=True)
    if ident is None:
        return
    for line in proc.stdout:
        reply = json.loads(line)
        if reply.get("id") == ident:
            if "error" in reply:
                raise RuntimeError(reply["error"])
            return reply["result"]
    raise RuntimeError("server closed before reply")


@contextmanager
def session(*cmd):
    proc = subprocess.Popen(cmd, cwd=home, env=env, stdin=subprocess.PIPE,
                            stdout=subprocess.PIPE, text=True)
    try:
        client = dict(name="dayknow_check", title="DayKnow", version="1")
        if cmd[0] == DK:
            rpc(proc, "initialize", dict(protocolVersion="2025-03-26",
                                         clientInfo=client, capabilities={}))
            rpc(proc, "notifications/initialized", {}, None)
        else:
            rpc(proc, "initialize", dict(clientInfo=client, capabilities={}))
            rpc(proc, "initialized", {}, None)
        yield proc
    finally:
        proc.stdin.close()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
        proc.stdout.close()


def call(proc, name, **args):
    result = rpc(proc, "tools/call", dict(name=name, arguments=args), 2)
    assert not result.get("isError"), result
    return json.loads(result["content"][0]["text"])


def publish_fixture(note):
    # Only in this fresh test home. No approval tool is exposed to MCP.
    master, slave = pty.openpty()
    try:
        with subprocess.Popen([DK, "review", note["id"], "-space", "fixture"],
                              cwd=home, env=env, stdin=slave, stdout=slave) as p:
            try:
                text = b""
                while b" > " not in text:
                    if not select.select([master], [], [], 8)[0]:
                        raise TimeoutError("review prompt")
                    text += os.read(master, 4096)
                assert b"synthetic evidence" in text
                os.write(master, b"publish\n")
                assert p.wait(timeout=8) == 0
            finally:
                if p.poll() is None:
                    p.kill()
    finally:
        os.close(master)
        os.close(slave)


def workflow():
    args = dict(task="T42", tags=["sqlite","guide"], type="solution", content="# SQLite\nsynthetic evidence", files=["db.go"])
    with session(*server) as p:
        draft = call(p, "propose_knowledge", **args)
        assert not call(p, "get_context", task="T42").get("sources")
    with session(*server) as p:
        assert call(p, "propose_knowledge", **args)["id"] == draft["id"]
    publish_fixture(draft)
    with session(*server, "--read-only") as p:
        tools = rpc(p, "tools/list", {}, 3)["tools"]
        assert {t["name"] for t in tools} == {
            "get_context", "search_knowledge", "get_links", "get_knowledge", "list_knowledge"}
        brief = call(p, "get_context", task="T42", type="solution", tags=["guide","sqlite"], files=["db.go"], limit=1)
        citation, = brief["sources"]
        assert call(p, "get_knowledge", **citation)["content"] == args["content"]
        assert not call(p, "get_context", tags=["unrelated"]).get("sources")
        stale = dict(citation, revision="0" * 64)
        denied = rpc(p, "tools/call", dict(name="get_knowledge", arguments=stale), 4)
        assert denied.get("isError"), denied
        assert not call(p, "get_context", task="T43").get("sources")
        assert call(p, "search_knowledge", query="SQLite", task="T42")[0]["id"] == draft["id"]
    print("MCP draft, retry, CLI fixture review, reopen, citations and isolation passed")


def clients(names):
    for name in names:
        run("bash", str(ROOT / "skills/install.sh"), name, str(home))
        print(run(name, "--version").strip())
        if name == "codex":
            run("codex", "mcp", "add", "dayknow", "--", *server)
            with session("codex", "app-server") as p:
                status = rpc(p, "mcpServerStatus/list", {}, 2)
                item = next(x for x in status["data"] if x["name"] == "dayknow")
                assert "get_context" in item["tools"], item
        else:
            run("claude", "mcp", "add", "--transport", "stdio", "--scope", "local",
                "dayknow", "--", *server)
            status = run("claude", "mcp", "get", "dayknow")
            assert "Connected" in status, status
        print(name, "MCP connected")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--clients", nargs="+", choices=["codex", "claude"], default=[])
    args = parser.parse_args()
    signal.alarm(120)
    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp).resolve()
        env = dict(PATH=os.environ["PATH"], HOME=str(home), DAYKNOW_HOME=str(home / "library"),
                   CODEX_HOME=str(home / ".codex"), CLAUDE_CONFIG_DIR=str(home / ".claude-config"),
                   CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1", LANG="en_US.UTF-8")
        (home / ".codex").mkdir()
        server = (DK, "mcp", "-space", "fixture", "--home", env["DAYKNOW_HOME"])
        run(DK, "init")
        workflow()
        clients(args.clients)
