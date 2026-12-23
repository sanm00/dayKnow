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
        assert all(t["annotations"].get("readOnlyHint") is True and
                   t["annotations"].get("openWorldHint") is False for t in tools)
        assert {t["name"] for t in tools} == {
            "get_context", "search_knowledge", "get_links", "get_knowledge", "list_knowledge"}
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


def setup_workflow():
    # Keep detected programs and every config root inside a disposable profile.
    profile = home / "test profile"
    profile.mkdir()
    settings = dict(env, HOME=str(profile), PATH=str(profile),
                    CODEX_HOME=str(profile / ".codex"),
                    CLAUDE_CONFIG_DIR=str(profile / ".claude"),
                    XDG_CONFIG_HOME=str(profile / ".config"))
    for name in ("codex", "claude", "cursor", "code", "gemini"):
        stub = profile / name
        stub.write_text("#!/bin/sh\nexit 1\n")
        stub.chmod(0o700)

    def agent(*args, fail=False):
        proc = subprocess.run([DK, "agent", *args, "--json"], cwd=profile,
                              env=settings, capture_output=True, text=True, timeout=30)
        value = json.loads(proc.stdout)
        assert (proc.returncode != 0) == fail and value["ok"] != fail, value
        return value.get("data")

    paths = {c["name"]: Path(c["config_path"]) for c in agent("list")["clients"]}
    assert set(paths) == {"codex", "claude", "cursor", "vscode", "gemini"}
    assert all(profile in f.parents for f in paths.values())
    agent("install", "cursor", "typo", fail=True)
    for option in ("--global", "--personal"):
        agent("install", option, fail=True)
    agent("install", "--space", "a", "--space", "b", fail=True)
    assert all(r["status"] == "would_install" for r in agent("install", "--dry-run")["clients"])
    assert not any(f.exists() for f in paths.values())
    assert agent("doctor", "codex", fail=True)["clients"][0]["status"] == "missing"
    assert all(r["status"] == "installed" for r in agent("install")["clients"])
    original = {name: path.read_bytes() for name, path in paths.items()}
    assert all(r["status"] == "configured" for r in agent("install")["clients"])
    report = agent("doctor")
    assert report["server"] == "read_and_propose" and report["client_access"] == "unverified"
    assert all(row["status"] == "configured" for row in report["clients"])
    assert report["review_mode"] == "smart" and report["space"] == "dayknow"
    registrations = {}
    for name, path in paths.items():
        assert original[name] == path.read_bytes()
        if name == "codex":
            assert "[mcp_servers.dayknow]" in path.read_text()
            continue
        entry = json.loads(path.read_text())["servers" if name == "vscode" else "mcpServers"]["dayknow"]
        assert entry["command"] == DK
        assert entry["args"] == ["mcp", "--home", settings["DAYKNOW_HOME"], "--space", "dayknow"]
        assert not (set(entry) - {"type", "command", "args"})
        registrations[name] = entry["args"]

    # Exercise two generated launch specifications in separate MCP processes.
    # No GUI client or model is needed for this shared-space check.
    with session(DK, *registrations["cursor"]) as p:
        note = call(p, "propose_knowledge", task="setup", content="# Sample\nSynthetic handoff")
        assert note["status"] == "published"
    with session(DK, *registrations["gemini"]) as p:
        source, = call(p, "get_context", task="setup")["sources"]
        assert source["id"] == note["id"] and source["revision"] == note["revision"]
        assert "Synthetic handoff" in call(p, "get_knowledge", **source)["content"]
    with session(*server) as p:
        assert not call(p, "get_context", task="setup").get("sources")

    paths["claude"].write_text('{"mcpServers":{"dayknow":{"command":"do-not-run"}}}')
    paths["cursor"].unlink()
    mixed = agent("install", "claude", "cursor", "--space", "fixture", "--read-only", fail=True)
    assert [c["status"] for c in mixed["clients"]] == ["conflict", "installed"]
    assert agent("doctor", "cursor", "--space", "fixture", "--read-only")["server"] == "read_only"
    paths["vscode"].unlink()
    agent("install", "copilot", "--default")
    assert agent("doctor", "vscode", "--default")["server"] == "read_only"
    print("Agent discovery, five clients, shared-space handoff, conflicts and MCP probes passed")


def clients(names):
    for name in names:
        run("bash", str(ROOT / "skills/install.sh"), name, str(home))
        print(run(name, "--version").strip())
        run(DK, "agent", "install", name, "--space", "fixture")
        if name == "codex":
            with session("codex", "app-server") as p:
                status = rpc(p, "mcpServerStatus/list", {}, 2)
                item = next(x for x in status["data"] if x["name"] == "dayknow")
                assert "get_context" in item["tools"], item
        else:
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
        setup_workflow()
        policy_workflow()
        workflow()
        clients(args.clients)
