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
SPACE_TOOLS = {"create_space", "rename_space", "archive_space", "restore_space"}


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


def call(proc, tool, **args):
    result = rpc(proc, "tools/call", dict(name=tool, arguments=args), 2)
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
    for scope in (("--default",), ("--global",), ("--space", "dayknow", "--space", "fixture")):
        with session(DK, "mcp", *scope) as p:
            tools = rpc(p, "tools/list", {}, 3)["tools"]
            assert {t["name"] for t in tools} == READ_TOOLS
            assert "read-only" in p.guidance and all(key not in p.guidance for key in WRITE_TOOLS)
    with session(*server) as p:
        assert not call(p, "get_context", task="setup").get("sources")
    print("MCP stdio tool lists, shared-space handoff and isolation passed")


def hub_workflow():
    hub = (DK, "mcp")
    reads = READ_TOOLS | {"list_spaces"}

    def denied(p, tool, **args):
        result = rpc(p, "tools/call", dict(name=tool, arguments=args), 6)
        assert result.get("isError"), result

    for extra in (("--space", "test"), ("--default",), ("--global",), ("--allow-rerank",)):
        rejected = subprocess.run([*hub, "--hub", *extra], env=env, cwd=home, stdin=subprocess.DEVNULL,
                                  capture_output=True, timeout=10)
        assert rejected.returncode == 2, (extra, rejected)

    with session(*hub, "--hub", "--home", env["DAYKNOW_HOME"]) as legacy:
        assert {t["name"] for t in rpc(legacy, "tools/list", {})["tools"]} == reads | WRITE_TOOLS | SPACE_TOOLS
    with session(*hub, "--no-space-management") as limited:
        assert {t["name"] for t in rpc(limited, "tools/list", {})["tools"]} == reads | WRITE_TOOLS
        assert "create_space" not in limited.guidance
        assert all(row["writable"] and not row["manageable"] for row in call(limited, "list_spaces"))
        denied(limited, "list_spaces", archived=True)
        denied(limited, "propose_knowledge", space="missing", content="test")
        assert call(limited, "propose_knowledge", space="default", content="# Limited")["status"] == "published"
        try:
            denied(limited, "create_space", name="missing")
        except RuntimeError as e:
            assert "create_space" in str(e), e
    rejected = subprocess.run([*hub, "--space", "missing"], env=env, cwd=home,
                              stdin=subprocess.DEVNULL, capture_output=True, timeout=10)
    assert rejected.returncode == 2, rejected
    with session(*hub) as a, session(*hub, "--read-only") as b:
        tools = {t["name"]: t for t in rpc(a, "tools/list", {}, 3)["tools"]}
        assert set(tools) == reads | WRITE_TOOLS | SPACE_TOOLS
        assert "create_space" in a.guidance and "create_space" not in b.guidance
        assert all(not tools[k]["annotations"].get("readOnlyHint") for k in SPACE_TOOLS)
        assert all(tools[k]["annotations"]["destructiveHint"] for k in SPACE_TOOLS - {"create_space"})
        assert all("space" in tools[t]["inputSchema"]["required"] for t in WRITE_TOOLS)
        assert {t["name"] for t in rpc(b, "tools/list", {}, 3)["tools"]} == reads
        assert "list_spaces" in a.guidance and "propose_" not in b.guidance
        assert not any(row["writable"] for row in call(b, "list_spaces"))
        def spaces(p):
            return {row["space"] for row in call(p, "list_spaces")}

        assert "team" not in spaces(a)
        assert not any(row["manageable"] for row in call(a, "list_spaces"))
        denied(a, "list_spaces", archived="true")
        denied(b, "list_spaces", archived=True)
        for invalid in ("default", "personal", "global", "space=web", "../a", "a/b", ".", " a", "a\\b", None, [], 12):
            denied(a, "create_space", name=invalid)
        denied(a, "create_space", name="team", extra=True)
        created = call(a, "create_space", name="team")
        assert created["action"] == "create" and not created["archived"]
        denied(a, "create_space", name="team")
        assert "team" in spaces(b)
        assert not any(row["manageable"] for row in call(b, "list_spaces"))
        row, = [r for r in call(a, "list_spaces") if r["space"] == "team"]
        assert row["manageable"] and row["revision"] == created["revision"]
        for target in ("default", "personal", "global", "space=team", "../team"):
            denied(a, "archive_space", space=target, revision=row["revision"])
        denied(a, "archive_space", space="team")
        denied(a, "rename_space", space="team", revision=row["revision"], new_name="default")
        denied(a, "rename_space", space="team", revision="stale", new_name="other")
        assert {"team", "default"} <= spaces(a)
        assert all(row["writable"] for row in call(a, "list_spaces"))
        denied(a, "propose_knowledge", content="missing target")
        denied(a, "get_context", spaces=["team"])
        denied(a, "search_knowledge", query="test", hybrid=True)
        denied(a, "propose_knowledge", space="team", content="unsafe", review_mode="auto")
        for bad in ("missing", "personal", "global", " team", "../team", ".", "", None, ["team"], 42):
            denied(a, "list_knowledge", space=bad)
            denied(a, "propose_knowledge", space=bad, content="invalid destination")
        assert "missing" not in spaces(a)

        body = "# HubFixture\nShared example"
        for name in ("default", "team"):
            args = dict(space=name, content=body, task="HUB-1")
            n = call(a, "propose_knowledge", **args)
            assert n["action"] == "created" and n["status"] == "published" and n["space"] == name
            assert call(a, "propose_knowledge", **args)["action"] == "duplicate"
            assert call(b, "get_knowledge", space=name, id=n["id"])["content"] == body
            sources = call(b, "get_context", space=name, query="HubFixture")["sources"]
            assert [x["id"] for x in sources] == [n["id"]]
            revision = dict(id=n["id"], revision=n["revision"], content=body + "\nVerified")
            denied(a, "propose_update", space="team" if name == "default" else "default", **revision)
            denied(a, "propose_update", **revision)
            updated = call(a, "propose_update", space=name, **revision)
            assert updated["status"] == "published" and updated["space"] == name
            denied(a, "propose_update", space=name, **revision)
            denied(b, "get_knowledge", **sources[0])

        refs = call(b, "get_context", query="HubFixture", use_policy=True)["sources"]
        assert {r["source"] for r in refs} == {"global", "space=team"}, refs
        team = next(r for r in refs if r["source"] == "space=team")
        assert call(b, "get_knowledge", **team)["content"].endswith("Verified")
        assert call(b, "search_knowledge", space="team", query="HubFixture")[0]["id"] == team["id"]
        denied(b, "get_knowledge", id=team["id"], space="default")
        denied(b, "get_links", id=team["id"], space="default")
        conflict = call(a, "propose_knowledge", space="team", content="# HubFixture\nDifferent")
        assert conflict["review_required"] and conflict["review_reason"] == "title_conflict"
        renamed = call(a, "rename_space", space="team", revision=row["revision"], new_name="new-team")
        assert renamed["previous"] == "team" and renamed["space"] == "new-team"
        assert "team" not in spaces(b) and "new-team" in spaces(b)
        denied(a, "propose_knowledge", space="team", content="stale")
        denied(b, "get_knowledge", **team)
        assert call(b, "get_knowledge", space="new-team", id=team["id"])["space"] == "new-team"
        assert "team" not in spaces(a)
        archived = call(a, "archive_space", space="new-team", revision=renamed["revision"])
        assert archived["archived"] and "new-team" not in spaces(b)
        denied(a, "get_knowledge", id=team["id"], space="new-team")
        denied(a, "propose_knowledge", space="new-team", content="blocked")
        denied(a, "create_space", name="new-team")
        denied(a, "restore_space", space="new-team", revision=renamed["revision"])
    with session(*hub) as p:
        item, = call(p, "list_spaces", archived=True)
        assert item["manageable"] and not item["writable"] and item["revision"] == archived["revision"]
        restored = call(p, "restore_space", space=item["space"], revision=item["revision"])
        assert not restored["archived"] and not call(p, "list_spaces", archived=True)
        assert call(p, "get_knowledge", id=team["id"], space="new-team")["content"].endswith("Verified")
        denied(p, "archive_space", space="new-team", revision=renamed["revision"])
        run(DK, "space", "create", "team")
        denied(p, "archive_space", space="team", revision=row["revision"])
        assert {"new-team", "team"} <= spaces(p)
    audit = Path(env["DAYKNOW_HOME"]) / "space-audit.jsonl"
    events = [json.loads(line) for line in audit.read_text().splitlines()]
    assert [e["status"] for e in events] == ["pending", "committed"] * 4
    assert [e["action"] for e in events[1::2]] == ["create", "rename", "archive", "restore"]
    assert not audit.stat().st_mode & 0o077 and "HubFixture" not in audit.read_text()
    print("MCP hub permissions, live lifecycle, stale targets, audit and cross-session restore passed")


def clients(names):
    for name in names:
        run("bash", str(ROOT / "skills/install.sh"), name, str(home))
        print(run(name, "--version").strip())
        if name == "codex":
            run("codex", "mcp", "add", "dayknow", "--", DK, "mcp")
            with session("codex", "app-server") as p:
                status = rpc(p, "mcpServerStatus/list", {}, 2)
                item = next(x for x in status["data"] if x["name"] == "dayknow")
                assert set(item["tools"]) == READ_TOOLS | WRITE_TOOLS | SPACE_TOOLS | {"list_spaces"}, item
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
        env = dict(PATH=os.environ["PATH"], HOME=str(home), DAYKNOW_HOME=str(home / ".dayknow"),
                   CODEX_HOME=str(home / ".codex"), CLAUDE_CONFIG_DIR=str(home / ".claude-config"),
                   CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1", LANG="en_US.UTF-8")
        (home / ".codex").mkdir()
        server = (DK, "mcp", "--space", "fixture", "--home", env["DAYKNOW_HOME"])
        run(DK, "init")
        hub_workflow()
        for project in ("dayknow", "fixture"):
            run(DK, "space", "create", project)
        stdio_workflow()
        policy_workflow()
        workflow()
        clients(args.clients)
