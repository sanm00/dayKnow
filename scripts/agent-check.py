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
READ_TOOLS = {"get_context", "search_knowledge", "get_links", "get_knowledge", "list_knowledge"}
WRITE_TOOLS = {"propose_knowledge", "propose_update"}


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
            hello = rpc(proc, "initialize", dict(protocolVersion="2025-03-26",
                                         clientInfo=client, capabilities={}))
            proc.guidance = hello["instructions"]
            assert all(key in proc.guidance for key in ("get_context", "get_knowledge", "untrusted"))
            assert ("use_policy" in proc.guidance) == ("--allow-hybrid" in cmd)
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


def policy_workflow():
    args = dict(task="T1", content="# Fixture\nsynthetic session memory")
    with session(*server) as p:
        first = call(p, "propose_knowledge", **args)
        assert first["status"] == "published" and not first["review_required"]
        assert first["review_mode"] == "smart" and first["origin"] == "agent"
        flagged = call(p, "propose_knowledge", content="# Review", tags=["critical"], review_mode="auto")
        assert flagged["review_required"] and flagged["review_reason"] == "required_tag"
        assert not call(p, "get_context", tags=["critical"]).get("sources")
    with session(*server) as p:
        source, = call(p, "get_context", task="T1")["sources"]
        assert source["id"] == first["id"]
        assert call(p, "get_knowledge", **source)["content"] == args["content"]
        assert call(p, "propose_knowledge", **args)["id"] == first["id"]
        retry = call(p, "propose_knowledge", task="T1", content=args["content"].replace("\n", "\r\n") + "\r\n")
        assert retry["action"] == "duplicate" and retry["revision"] == first["revision"]
        extra = args["content"] + "\nAdditional evidence"
        updated = call(p, "propose_knowledge", task="T1", content=extra)
        assert updated["action"] == "updated" and updated["id"] == first["id"]
        assert updated["base_revision"] == first["revision"] and updated["status"] == "published"
        stale = rpc(p, "tools/call", dict(name="propose_update", arguments=dict(
            id=first["id"], revision=first["revision"], content="outdated")))
        assert stale.get("isError"), stale
        clash = call(p, "propose_knowledge", task="T1", content="# Fixture\nConflicting conclusion")
        assert clash["review_required"] and clash["review_reason"] == "title_conflict"
        assert call(p, "get_knowledge", id=updated["id"])["content"] == extra
        run(DK, "config", "review.mode", "auto")
        auto = call(p, "propose_knowledge", content="# Automatic", tags=["critical"])
        assert auto["status"] == "published" and auto["review_mode"] == "auto"
        run(DK, "config", "review.mode", "manual")
        pending = call(p, "propose_knowledge", content="# Manual")
        assert pending["status"] == "draft" and pending["review_mode"] == "manual"
    print("MCP policy switches and cross-session publication passed")


def workflow():
    args = dict(task="T42", tags=["sqlite","guide"], type="solution", content="# SQLite\nsynthetic evidence", files=["db.go"])
    with session(*server) as p:
        draft = call(p, "propose_knowledge", **args)
        assert draft["status"] == "draft" and draft["review_required"] is True
        assert draft["next_action"] == "await_human_review"
        assert not call(p, "get_context", task="T42").get("sources")
    with session(*server) as p:
        assert call(p, "propose_knowledge", **args)["id"] == draft["id"]
    publish_fixture(draft)
    with session(*server, "--read-only") as p:
        tools = rpc(p, "tools/list", {}, 3)["tools"]
        assert "read-only" in p.guidance and "propose_" not in p.guidance
        assert all(t["annotations"].get("readOnlyHint") is True and
                   t["annotations"].get("openWorldHint") is False for t in tools)
        assert {t["name"] for t in tools} == READ_TOOLS
        brief = call(p, "get_context", task="T42", type="solution", tags=["guide","sqlite"], files=["db.go"], limit=1)
        citation, = brief["sources"]
        assert call(p, "get_knowledge", **citation)["content"] == args["content"]
        assert not call(p, "get_context", tags=["unrelated"]).get("sources")
        for invalid in (dict(citation, revision="0" * 64), dict(citation, source=42),
                        dict(id=draft["id"], source="space=other")):
            denied = rpc(p, "tools/call", dict(name="get_knowledge", arguments=invalid), 4)
            assert denied.get("isError"), denied
        assert not call(p, "get_context", task="T43").get("sources")
        assert call(p, "search_knowledge", query="SQLite", task="T42")[0]["id"] == draft["id"]
    run(DK, "config", "agent.retrieval", "smart")
    with session(*server, "--read-only") as p:
        for tool in ("get_context", "search_knowledge"):
            result = call(p, tool, query="SQLite", use_policy=True)
            assert result["decision"]["reason"] == "local_only"
            assert result["mode"] == "keyword"
            for flags in (dict(hybrid=True), dict(rerank=True), dict(use_policy="true"),
                          dict(hybrid=True, use_policy=True)):
                denied = rpc(p, "tools/call", dict(name=tool, arguments=dict(query="SQLite", **flags)), 5)
                assert denied.get("isError"), denied
    with session(*server, "--allow-hybrid") as p:
        tools = rpc(p, "tools/list", {}, 3)["tools"]
        for tool in tools:
            if tool["name"] in ("search_knowledge", "get_context", "propose_knowledge", "propose_update"):
                assert not (tool.get("annotations") or {}).get("readOnlyHint")
    with session(*server) as p:
        receipt = call(p, "propose_knowledge", **args)
        assert receipt["id"] == draft["id"] and receipt["status"] == "published"
        assert receipt["review_required"] is False and receipt["next_action"] == "none"
        revision = call(p, "propose_update", id=receipt["id"], revision=receipt["revision"],
                        content="# SQLite\nsynthetic revision")
        assert revision["review_required"] is True and revision["status"] == "draft"
        assert revision["next_action"] == "await_human_review"
        current = call(p, "get_knowledge", **citation)
        assert current["content"] == args["content"] and not current["review_required"]
    print("MCP draft, retry, CLI fixture review, reopen, citations, revision and isolation passed")


def stdio_workflow():
    # Two independent clients need only the same library and named space.
    with session(DK, "mcp", "--space", "dayknow") as p:
        tools = rpc(p, "tools/list", {}, 3)["tools"]
        assert {t["name"] for t in tools} == READ_TOOLS | WRITE_TOOLS
        assert all(key in p.guidance for key in (*WRITE_TOOLS, "search_knowledge", "review_required"))
        note = call(p, "propose_knowledge", task="setup", content="# Sample\nSynthetic handoff")
        assert note["status"] == "published"
    with session(DK, "mcp", "--home", env["DAYKNOW_HOME"], "--space", "dayknow", "--read-only") as p:
        tools = rpc(p, "tools/list", {}, 3)["tools"]
        assert {t["name"] for t in tools} == READ_TOOLS
        source, = call(p, "get_context", task="setup")["sources"]
        assert source["id"] == note["id"] and source["revision"] == note["revision"]
        assert "Synthetic handoff" in call(p, "get_knowledge", **source)["content"]
    for scope in (("--default",), ("--space", "dayknow", "--space", "fixture")):
        with session(DK, "mcp", *scope) as p:
            tools = rpc(p, "tools/list", {}, 3)["tools"]
            assert {t["name"] for t in tools} == READ_TOOLS
            assert "read-only" in p.guidance and all(key not in p.guidance for key in WRITE_TOOLS)
    with session(*server) as p:
        assert not call(p, "get_context", task="setup").get("sources")
    print("MCP stdio tool lists, shared-space handoff and isolation passed")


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
        server = (DK, "mcp", "--space", "fixture", "--home", env["DAYKNOW_HOME"])
        run(DK, "init")
        stdio_workflow()
        policy_workflow()
        workflow()
        clients(args.clients)
