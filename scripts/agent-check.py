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
READ_TOOLS = {"check_task_reviews", "get_context", "search_knowledge", "get_links", "get_knowledge", "list_knowledge"}
WRITE_TOOLS = {"propose_knowledge", "propose_update", "defer_recheck"}
SPACE_TOOLS = {"create_space", "rename_space", "archive_space", "restore_space"}


ASSESSMENT = dict(scenario="Choose lock order on a later migration", reuse="recurring",
                  gain="non_obvious", impact="decision", durability="lasting", evidence="verified")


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
            for tool in rpc(proc, "tools/list", {}, 48)["tools"]:
                if tool["name"] in WRITE_TOOLS:
                    assert "default long-term knowledge base" in proc.guidance
                    assert "owner=agent" in proc.guidance and "owner=user" in proc.guidance
                    if tool["name"] == "propose_knowledge":
                        assert "owner=agent" in tool["description"] and "owner=user" in tool["description"]
                        assert "automatic saves" in tool["inputSchema"]["properties"]["owner"]["description"]
                    else:
                        assert "Preserve ownership" in tool["description"]
                schema = tool["outputSchema"]
                assert schema["type"] == "object"
                if tool["name"] in ("list_spaces", "list_knowledge", "search_knowledge"):
                    assert schema["required"] == ["items"] and schema["properties"]["items"]["type"] == "array"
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
    obj = result["structuredContent"]
    assert isinstance(obj, dict) and obj == json.loads(result["content"][0]["text"])
    if tool in ("list_spaces", "list_knowledge", "search_knowledge"):
        assert isinstance(obj["items"], list) and all(isinstance(x, dict) for x in obj["items"])
        if tool != "search_knowledge":
            return obj["items"]
    return obj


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


def value_workflow():
    """Test the actual tool schema, validation and non-persistence on both connection types."""
    for command, target in [(server, {}), ((DK, "mcp"), {"space": "fixture"})]:
        with session(*command) as client:
            assert "value_assessment" in client.guidance
            schema = next(t for t in rpc(client, "tools/list", {})["tools"] if t["name"] == "propose_knowledge")
            fields = schema["inputSchema"]["properties"]["value_assessment"]
            assert set(fields["required"]) == set(ASSESSMENT) and fields["additionalProperties"] is False
            proposal = dict(target, content="# DisposableObservation\nSynthetic one-off result", task="value-check")
            for extra in [{}, {"value_assessment": None}, {"value_assessment": {}},
                          {"value_assessment": dict(ASSESSMENT, reuse="bad")},
                          {"value_assessment": dict(ASSESSMENT, scenario=False)},
                          {"value_assessment": dict(ASSESSMENT, level="high")}]:
                response = rpc(client, "tools/call", dict(name="propose_knowledge", arguments=dict(proposal, **extra)))
                assert response.get("isError"), response
            rejected = dict(ASSESSMENT, reuse="one_off", scenario="PrivateScenarioFixture")
            skip = call(client, "propose_knowledge", **proposal, value_assessment=rejected)
            assert skip["status"] == skip["action"] == "skipped" and not skip.get("id") and not skip.get("revision")
            assert skip["skip_reason"] == "no_reuse_scenario" and not skip["review_required"]
            assert "PrivateScenarioFixture" not in json.dumps(skip) and "DisposableObservation" not in json.dumps(skip)
            assert not call(client, "search_knowledge", query="DisposableObservation", **target)["items"]
            ctx = call(client, "get_context", task="value-check", **target)
            assert not ctx.get("sources") and not ctx.get("reference_candidates")
            assert not json.loads(run(DK, "review", "-s", "fixture", "--json"))["data"]
    print("Mandatory value assessments and skipped writes passed")


def policy_workflow():
    args = dict(task="T1", content="# Fixture\nsynthetic session memory")
    with session(*server) as p:
        first = call(p, "propose_knowledge", value_assessment=ASSESSMENT, **args)
        assert first["status"] == "published" and not first["review_required"]
        assert first["review_mode"] == "smart" and first["origin"] == "agent"
        assert first["owner"] == "agent" and first["value_level"] == "high"
        flagged = call(p, "propose_knowledge", value_assessment=ASSESSMENT, content="# Review", tags=["critical"], review_mode="auto")
        assert flagged["review_required"] and flagged["review_reason"] == "required_tag"
        assert not call(p, "get_context", tags=["critical"]).get("sources")
    with session(*server) as p:
        source, = call(p, "get_context", task="T1")["sources"]
        assert source["id"] == first["id"]
        assert call(p, "get_knowledge", **source)["content"] == args["content"]
        assert call(p, "propose_knowledge", value_assessment=ASSESSMENT, **args)["id"] == first["id"]
        retry = call(p, "propose_knowledge", value_assessment=ASSESSMENT, task="T1", content=args["content"].replace("\n", "\r\n") + "\r\n")
        assert retry["action"] == "duplicate" and retry["revision"] == first["revision"]
        extra = args["content"] + "\nAdditional evidence"
        updated = call(p, "propose_knowledge", value_assessment=ASSESSMENT, task="T1", content=extra)
        assert updated["action"] == "updated" and updated["id"] == first["id"]
        assert updated["base_revision"] == first["revision"] and updated["status"] == "published"
        stale = rpc(p, "tools/call", dict(name="propose_update", arguments=dict(
            id=first["id"], revision=first["revision"], content="outdated")))
        assert stale.get("isError"), stale
        clash = call(p, "propose_knowledge", value_assessment=ASSESSMENT, task="T1", content="# Fixture\nConflicting conclusion")
        assert clash["review_required"] and clash["review_reason"] == "title_conflict"
        assert call(p, "get_knowledge", id=updated["id"])["content"] == extra
        run(DK, "config", "review.mode", "auto")
        auto = call(p, "propose_knowledge", value_assessment=ASSESSMENT, content="# Automatic", tags=["critical"])
        assert auto["status"] == "published" and auto["review_mode"] == "auto"
        run(DK, "config", "review.mode", "manual")
        pending = call(p, "propose_knowledge", value_assessment=ASSESSMENT, content="# Manual")
        assert pending["status"] == "draft" and pending["review_mode"] == "manual"
    print("MCP policy switches and cross-session publication passed")


def workflow():
    args = dict(task="T42", tags=["sqlite","guide"], type="solution", content="# SQLite\nsynthetic evidence", files=["db.go"])
    with session(*server) as p:
        draft = call(p, "propose_knowledge", value_assessment=ASSESSMENT, **args)
        assert draft["status"] == "draft" and draft["review_required"] is True
        assert draft["next_action"] == "await_human_review"
        assert not call(p, "get_context", task="T42").get("sources")
    with session(*server) as p:
        assert call(p, "propose_knowledge", value_assessment=ASSESSMENT, **args)["id"] == draft["id"]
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
        assert call(p, "search_knowledge", query="SQLite", task="T42")["items"][0]["id"] == draft["id"]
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
        receipt = call(p, "propose_knowledge", value_assessment=ASSESSMENT, **args)
        assert receipt["id"] == draft["id"] and receipt["status"] == "published"
        assert receipt["review_required"] is False and receipt["next_action"] == "none"
        revision = call(p, "propose_update", id=receipt["id"], revision=receipt["revision"],
                        content="# SQLite\nsynthetic revision")
        assert revision["review_required"] is True and revision["status"] == "draft"
        assert revision["next_action"] == "await_human_review"
        assert revision["owner"] == draft["owner"] == "agent"
        current = call(p, "get_knowledge", **citation)
        assert current["content"] == args["content"] and not current["review_required"]
    print("MCP draft, retry, CLI fixture review, reopen, citations, revision and isolation passed")


def stdio_workflow():
    # Two independent clients need only the same library and named space.
    with session(DK, "mcp", "--space", "dayknow") as p:
        tools = rpc(p, "tools/list", {}, 3)["tools"]
        assert {t["name"] for t in tools} == READ_TOOLS | WRITE_TOOLS
        assert all(key in p.guidance for key in (*WRITE_TOOLS, "search_knowledge", "review_required"))
        note = call(p, "propose_knowledge", value_assessment=ASSESSMENT, task="setup", content="# Sample\nSynthetic handoff")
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
        denied(limited, "propose_knowledge", value_assessment=ASSESSMENT, space="missing", content="test")
        assert call(limited, "propose_knowledge", value_assessment=ASSESSMENT, space="default", content="# Limited")["status"] == "published"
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
        denied(a, "propose_knowledge", value_assessment=ASSESSMENT, content="missing target")
        denied(a, "get_context", spaces=["team"])
        denied(a, "search_knowledge", query="test", hybrid=True)
        denied(a, "propose_knowledge", value_assessment=ASSESSMENT, space="team", content="unsafe", review_mode="auto")
        for bad in ("missing", "personal", "global", " team", "../team", ".", "", None, ["team"], 42):
            denied(a, "list_knowledge", space=bad)
            denied(a, "propose_knowledge", value_assessment=ASSESSMENT, space=bad, content="invalid destination")
        assert "missing" not in spaces(a)

        body = "# HubFixture\nShared example"
        for name in ("default", "team"):
            args = dict(space=name, content=body, task="HUB-1")
            n = call(a, "propose_knowledge", value_assessment=ASSESSMENT, **args)
            assert n["action"] == "created" and n["status"] == "published" and n["space"] == name
            assert call(a, "propose_knowledge", value_assessment=ASSESSMENT, **args)["action"] == "duplicate"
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
        assert call(b, "search_knowledge", space="team", query="HubFixture")["items"][0]["id"] == team["id"]
        denied(b, "get_knowledge", id=team["id"], space="default")
        denied(b, "get_links", id=team["id"], space="default")
        conflict = call(a, "propose_knowledge", value_assessment=ASSESSMENT, space="team", content="# HubFixture\nDifferent")
        assert conflict["review_required"] and conflict["review_reason"] == "title_conflict"
        renamed = call(a, "rename_space", space="team", revision=row["revision"], new_name="new-team")
        assert renamed["previous"] == "team" and renamed["space"] == "new-team"
        assert "team" not in spaces(b) and "new-team" in spaces(b)
        denied(a, "propose_knowledge", value_assessment=ASSESSMENT, space="team", content="stale")
        denied(b, "get_knowledge", **team)
        assert call(b, "get_knowledge", space="new-team", id=team["id"])["space"] == "new-team"
        assert "team" not in spaces(a)
        archived = call(a, "archive_space", space="new-team", revision=renamed["revision"])
        assert archived["archived"] and "new-team" not in spaces(b)
        denied(a, "get_knowledge", id=team["id"], space="new-team")
        denied(a, "propose_knowledge", value_assessment=ASSESSMENT, space="new-team", content="blocked")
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


def privacy_workflow():
    # Run last, in this disposable home only. Exercise both selectors and all reads.
    run(DK, "config", "review.mode", "auto")
    body = "# Coordinator fake@example.invalid\nNotice 密码是 MarkerFixture，周五值班。"
    with session(*server) as p:
        row = call(p, "propose_knowledge", value_assessment=ASSESSMENT, content=body, tags=["privacy-fixture"],
                   files=["file@example.invalid"], task="privacy-check")
        assert row["redacted"] and row["status"] == "published"
        link = call(p, "propose_knowledge", value_assessment=ASSESSMENT, content="# Link\n[[" + row["id"] + "]]")
    local = json.loads(run(DK, "show", row["id"], "--space", "fixture", "--json"))["data"]
    assert local["content"] == body and local["sensitivity"]["has_sensitive"]
    for cmd in (server, (DK, "mcp", "--read-only")):
        with session(*cmd) as p:
            doc = call(p, "get_knowledge", id=row["id"], revision=row["revision"])
            assert "[PASSWORD]" in doc["content"] and "周五值班" in doc["content"]
            assert doc["redacted"] and "[EMAIL]" in doc["title"]
            ctx = call(p, "get_context", query="Coordinator")
            assert row["id"] in ctx["markdown"] and "[PASSWORD]" in ctx["markdown"]
            hits = call(p, "search_knowledge", query="Coordinator")["items"]
            assert hits[0]["id"] == row["id"]
            assert not call(p, "search_knowledge", query="MarkerFixture")["items"]
            links = call(p, "get_links", id=link["id"])
            assert links["outgoing"][0]["redacted"]
            notes = call(p, "list_knowledge")
            assert any(n["id"] == row["id"] and n["redacted"] for n in notes)
            output = json.dumps([row, doc, ctx, hits, links, notes])
            assert all(v not in output for v in ("MarkerFixture", "example.invalid", "findings"))
    with session(*server) as p:
        result = rpc(p, "tools/call", dict(name="propose_update", arguments=dict(
            id=row["id"], revision=row["revision"], content=doc["content"])))
        assert result.get("isError") and "local editing" in str(result)
    print("MCP privacy checks passed for fixed and hub sessions")


def privacy_corpus():
    cases = json.loads((ROOT / "internal/privacy/testdata/acceptance.json").read_text())
    raw_space = "spacefixture@example.invalid"
    with session(DK, "mcp") as p:
        created = call(p, "create_space", name=raw_space)
        alias = created["space"]
        assert alias.startswith("masked-") and created["source"] == "space=" + alias
        rows = call(p, "list_spaces")
        assert any(x["space"] == alias and x["writable"] for x in rows)
        assert raw_space not in json.dumps([created, rows])
        refs = []
        for i, case in enumerate(cases):
            header = f"# PrivacyCorpus{i:03}\n"
            doc = call(p, "propose_knowledge", space=alias, owner="user", content=header + case["input"],
                       task=f"PrivacyCorpus{i:03}")
            assert doc["status"] == "published" and doc["space"] == alias
            assert doc["content"] == header + case["expected"], case["id"]
            assert bool(doc.get("redacted")) == bool(case.get("type")), case["id"]
            refs.append((doc["id"], doc["revision"], doc["content"]))

    for cmd in ((DK, "mcp", "--read-only"), (DK, "mcp", "--space", raw_space, "--read-only")):
        with session(*cmd) as p:
            for i, (ident, revision, content) in enumerate(refs):
                ref = dict(id=ident, revision=revision, owner="user", source="space=" + alias)
                doc = call(p, "get_knowledge", **ref)
                assert doc["space"] == alias and doc["content"] == content
                query = f"PrivacyCorpus{i:03}"
                ctx = call(p, "get_context", task=query)
                assert ctx["sources"] == [ref] and content in ctx["markdown"], query
                hits = call(p, "search_knowledge", query=query)["items"]
                assert hits[0]["space"] == alias and hits[0]["id"] == ident
                assert raw_space not in json.dumps([doc, ctx, hits])
            assert raw_space not in json.dumps(call(p, "list_knowledge"))
    print(f"MCP privacy corpus passed for {len(cases)} cases, fixed and hub reads")


def memory_recheck():
    space = "recheck-fixture"
    run(DK, "space", "create", space)
    run(DK, "config", "review.mode", "smart")
    with session(DK, "mcp") as client:
        def denied(name, **args):
            assert rpc(client, "tools/call", dict(name=name, arguments=args)).get("isError")

        body = "# RecallFixture\nHistorical test solution"
        old = call(client, "propose_knowledge", value_assessment=ASSESSMENT, space=space, owner="agent", content=body,
                   review_after="2000-01-01", files=["demo.go"])
        query = dict(space=space, query="RecallFixture")
        brief = call(client, "get_context", **query)
        assert not brief.get("sources") and not brief["markdown"]
        lead, = brief["reference_candidates"]
        assert lead["id"] == old["id"] and lead["requires_verification"] and lead["space"] == space
        assert "check_task_reviews" in client.guidance and "defer_recheck" in client.guidance
        assert "check_task_reviews" in brief["task_end_check"]
        assert lead["review_action"] == "verify_evidence"
        key = lead["review_id"]
        def check(connection, *keys):
            return call(connection, "check_task_reviews", review_ids=list(keys))
        result = check(client, key, key)
        assert result["needs_review"] == 1 and len(result["items"]) == 1
        assert result["items"][0]["status"] == "needs_review"
        assert body not in json.dumps(result)
        for invalid in ([], [123], "bad", [key]*33, ["invalid"]):
            denied("check_task_reviews", review_ids=invalid)
        other = call(client, "get_context", **query)["reference_candidates"][0]["review_id"]
        assert key != other
        with session(DK, "mcp", "--read-only") as reader:
            assert check(reader, key)["items"][0]["status"] == "unavailable"
            ro, = call(reader, "get_context", **query)["reference_candidates"]
            assert ro["review_action"] == "read_only"
            assert check(reader, ro["review_id"])["items"][0]["status"] == "read_only"
            assert "defer_recheck" not in reader.guidance
        defer = dict(space=space, review_id=other, reason="tests_unavailable")
        for invalid in (dict(defer, space="default"), dict(defer, reason="arbitrary free text"),
                        dict(defer, review_id="0"*32), dict(defer, space_revision="0"*64)):
            denied("defer_recheck", **invalid)
        deferred = call(client, "defer_recheck", **defer)
        assert deferred["status"] == "deferred" and deferred["at"]
        assert call(client, "defer_recheck", **defer) == deferred
        assert check(client, other)["items"] == [deferred]
        assert check(client, key)["needs_review"] == 1
        assert lead["issues"] == ["due"] and 0 < brief["reference_estimated_tokens"] <= 160
        assert not call(client, "get_context", current_only=True, **query).get("reference_candidates")
        assert not json.loads(run(DK, "context", "RecallFixture", "-s", space, "--current-only", "--json"))["data"].get("reference_candidates")
        denied("get_context", current_only="true", **query)
        edit = dict(space=space, id=lead["id"], revision=lead["revision"])
        denied("get_knowledge", **edit, source=lead["source"])
        original = call(client, "get_knowledge", space=space, id=lead["id"])
        assert original["revision"] == lead["revision"]
        review = dict(edit, review_id=key, content=original["content"], verification_reason="checked local fixture",
                      review_after="2099-01-01", files=["new.go"])
        for bad in (dict(review, review_id="0"*32), dict(review, verification_reason=""), dict(review, review_after="2000-01-01"),
                    dict(review, files=[]), dict(review, commit="HEAD"), dict(review, files=["../a"])):
            denied("propose_update", **bad)
        updated = call(client, "propose_update", **review)
        assert updated["status"] == "published" and updated["action"] == "updated"
        assert updated["id"] == lead["id"] and updated["base_revision"] == lead["revision"]
        assert updated["recheck_result"] == "confirmed" and updated["verification_source"] == "agent"
        checked = check(client, key)
        assert checked["needs_review"] == 0 and checked["items"][0]["status"] == "confirmed"
        assert checked["unresolved"] == 0
        changed = check(client, other)
        assert changed["unresolved"] == 1 and changed["items"][0]["status"] == "revision_changed"
        assert "checked local fixture" not in json.dumps(checked)
        history = json.loads(run(DK, "history", old["id"], "-s", space, "--rechecks", "--json"))["data"]
        assert [a["result"] for a in history] == ["confirmed", "deferred"]
        assert history[1]["reason"] == "tests_unavailable" and history[0]["reason"] == "checked local fixture"
        denied("defer_recheck", **defer)
        assert updated["verified_at"] and updated["next_review"] == review["review_after"]
        assert updated["files"] == ["new.go"] and updated["freshness"] == "current"
        assert review["verification_reason"] not in json.dumps(updated)
        denied("propose_update", **review)
        brief = call(client, "get_context", **query)
        assert not brief.get("reference_candidates")
        ref, = brief["sources"]
        assert call(client, "get_knowledge", **ref)["revision"] == updated["revision"]
        assert "review_id" not in json.dumps(brief) and "task_end_check" not in brief
        user = call(client, "propose_knowledge", space=space, owner="user",
                    content="# UserRecheckFixture", review_after="2000-01-01")
        item, = call(client, "get_context", space=space, query="UserRecheckFixture")["reference_candidates"]
        assert item["review_action"] == "manual_only"
        denied("defer_recheck", **dict(defer, review_id=item["review_id"]))
        denied("propose_update", **dict(review, review_id=item["review_id"], id=user["id"], revision=user["revision"]))
        pending = call(client, "propose_knowledge", value_assessment=ASSESSMENT, space=space, owner="agent",
                       content="# ManualRecheckFixture", review_after="2000-01-01")
        run(DK, "config", "review.mode", "manual")
        with session(DK, "mcp", "--space", space) as fixed:
            item, = call(fixed, "get_context", query="ManualRecheckFixture")["reference_candidates"]
            update = dict(review, id=pending["id"], revision=pending["revision"],
                          review_id=item["review_id"], content="# ManualRecheckFixture\ncorrected")
            del update["space"]
            draft = call(fixed, "propose_update", **update)
            assert draft["status"] == "draft"
            assert check(fixed, item["review_id"])["items"][0]["status"] == "pending_review"
            assert call(fixed, "get_knowledge", id=pending["id"])["revision"] == pending["revision"]
        run(DK, "config", "review.mode", "smart")
    print("Historical recall, task checks, isolated deferrals and strict citation checks passed")


def management_workflow():
    run(DK, "config", "review.mode", "auto")
    run(DK, "space", "create", "policy-fixture")

    def cli(*args):
        return json.loads(run(DK, *args, "--json"))["data"]

    def fail(*args):
        p = subprocess.run([DK, *args, "--json"], cwd=home, env=env, text=True,
                           timeout=10, capture_output=True)
        assert p.returncode != 0
        return json.loads(p.stdout)["error"]["code"]

    def confirm(args, answer):
        master, slave = pty.openpty()
        try:
            with subprocess.Popen([DK, *args], cwd=home, env=env,
                                  stdin=slave, stdout=slave, stderr=slave) as proc:
                try:
                    data = b""
                    while b" > " not in data:
                        if not select.select([master], [], [], 8)[0]:
                            raise TimeoutError("confirmation prompt")
                        data += os.read(master, 4096)
                    os.write(master, (answer + "\n").encode())
                    return proc.wait(timeout=10), data.decode()
                finally:
                    if proc.poll() is None:
                        proc.kill()
        finally:
            os.close(master)
            os.close(slave)

    with session(DK, "mcp") as client:
        space = "policy-fixture"
        a, b = [call(client, "propose_knowledge", value_assessment=ASSESSMENT, space=space,
                     content=f"# TestRule{num}\nretry_count={num}") for num in (3, 8)]
        assert b["issues"] == ["conflict"]
        assert rpc(client, "tools/call", dict(name="get_knowledge", arguments=dict(
            space=space, id=a["id"], revision=a["revision"])))["isError"]
        verified = cli("verify", a["id"], "--revision", a["revision"],
                       "--review-after", "2099-01-01", "--reason", "local evidence")
        assert verified["verification_reason"] == "local evidence"
        view = call(client, "get_knowledge", id=a["id"], space=space)
        assert view["next_review"] == "2099-01-01" and "verification_reason" not in view
        assert "conflict" in view["issues"]
        assert len(cli("issue", "list", "--kind", "conflict", "-s", space)) == 2
        assert call(client, "get_context", space=space, query="retry_count")["excluded"] == {"conflict": 2}
        assert fail("delete", a["id"]) == "archive_required"
        cli("supersede", a["id"], b["id"], "--revision", a["revision"],
            "--new-revision", b["revision"])
        ref, = cli("context", "retry_count")["sources"]
        assert ref["id"] == b["id"]
        assert not cli("context", "retry_count", "--default").get("sources")
        assert ref in call(client, "get_context", query="retry_count")["sources"]
        assert call(client, "get_knowledge", **ref)["content"] == b["content"]
        assert call(client, "get_knowledge", id=a["id"])["superseded_by"] == b["id"]
        assert fail("rm", b["id"]) == "invalid_input"
        for action in ("archive", "unarchive", "archive"):
            cli(action, b["id"], "--yes", "--revision", b["revision"])
            if action == "archive":
                assert not call(client, "get_context", space=space).get("sources")
                assert rpc(client, "tools/call", dict(name="get_knowledge", arguments=ref))["isError"]
            else:
                assert call(client, "get_knowledge", **ref)["id"] == b["id"]
        backup, restored = home / "policy-backup", home / "policy-restore"
        run(DK, "backup", str(backup))
        run(DK, "restore", str(backup), str(restored))
        preserved = cli("show", a["id"], "--home", str(restored))
        assert preserved["superseded_by"] == b["id"] and preserved["next_review"] == "2099-01-01"
        assert cli("show", b["id"], "--archived", "--home", str(restored))["status"] == "archived"
        assert cli("list", "-s", space, "--archived", "--owner", "agent")[0]["id"] == b["id"]
        assert cli("show", b["id"], "--archived")["status"] == "archived"
        assert fail("delete", b["id"]) == "invalid_input"
        assert cli("delete", b["id"], "--dry-run")["references"] == 1
        assert confirm(["delete", b["id"]], "cancel")[0] != 0
        assert cli("show", b["id"], "--archived")["id"] == b["id"]
        code, prompt = confirm(["delete", b["id"]], b["id"])
        assert code == 0 and b["id"] in prompt and space in prompt and b["title"] in prompt
        assert not cli("ls", "-s", space, "--archived", "--owner", "agent")
        assert fail("unarchive", b["id"], "--yes", "--revision", b["revision"]) == "not_found"
        assert confirm(["space", "archive", space], space)[0] == 0
        assert not any(x["space"] == space for x in call(client, "list_spaces"))
        cli("space", "unarchive", space)
        assert call(client, "get_knowledge", id=a["id"])["issues"] == ["superseded"]
    print("Conflict, replacement, scoped context, archive and human-only deletion passed")


def versioned_memory():
    """Switch branches while a single stdio MCP connection remains open."""
    space = "version-fixture"
    repo = home / space
    repo.mkdir()
    def git(*args):
        return run("git", "-C", str(repo), "-c", "user.name=Fixture", "-c",
                   "user.email=t@example.invalid", "-c", "commit.gpgsign=false", *args).strip()

    def commit(value):
        (repo / "rules").write_text(value)
        git("add", "rules")
        git("commit", "-qm", "fixture")
        return git("rev-parse", "HEAD")

    git("init", "-q", "-b", "release")
    base = commit("3")
    run(DK, "space", "create", space)
    for args in [("bind", space), ("repo", "remember")]:
        subprocess.check_call([DK, "space", *args], cwd=repo, env=env, stdout=subprocess.DEVNULL)
    run(DK, "config", "review.mode", "smart")
    with session(DK, "mcp") as client:
        def context():
            return call(client, "get_context", space=space, query="VersionFixture")
        original = call(client, "propose_knowledge", value_assessment=ASSESSMENT, space=space, owner="agent", commit=base,
                        files=["rules"], content="# VersionFixture\nretry_count=3")
        source, = context()["sources"]
        assert call(client, "get_knowledge", **source)["applicability"] == "exact"
        git("switch", "-qc", "feature")
        head = commit("8")
        brief = context()
        assert not brief.get("sources") and not brief["markdown"]
        lead, = brief["reference_candidates"]
        assert lead["validity"] == "current" and lead["applicability"] == "changed"
        assert rpc(client, "tools/call", dict(name="get_knowledge", arguments=source))["isError"]
        receipt = call(client, "propose_update", space=space, id=original["id"], revision=original["revision"],
                       review_id=lead["review_id"], content="# VersionFixture\nretry_count=8",
                       verification_reason="checked rules", review_after="2099-01-01", commit=head, files=["rules"])
        assert receipt["status"] == "published" and receipt["id"] != original["id"], receipt
        def check():
            return call(client, "check_task_reviews", review_ids=[lead["review_id"]])["items"][0]["status"]
        assert check() == "corrected"
        brief = context()
        assert not brief.get("reference_candidates")
        current, = brief["sources"]
        assert call(client, "get_knowledge", **current)["id"] == receipt["id"]
        git("switch", "-q", "release")
        assert check() == "still_stale"
        assert context()["sources"] == [source]
        assert call(client, "get_knowledge", **source)["revision"] == original["revision"]
    print("Version-specific recall, citation checks and tracked rechecks passed")


def project_workflow():
    """One MCP connection must not carry the last project into the next task."""
    def cli(cwd, *args, body=None, error=None):
        result = subprocess.run([DK, *args, "--json"], cwd=cwd, env=env,
                                input=body, capture_output=True, text=True, timeout=15)
        obj = json.loads(result.stdout)
        if error:
            assert result.returncode and obj["error"]["code"] == error, obj
            return
        assert result.returncode == 0, obj
        return obj["data"]

    projects = [home / name for name in ("alpha", "beta", "unknown")]
    for project in projects:
        project.mkdir()
    a, b, unknown = projects
    cli(unknown, "add", "-", body="# Unknown", error="space_required")
    cli(unknown, "space", "create", "common", error="invalid_input")
    cli(unknown, "add", "-", "-s", "typo", body="blocked", error="invalid_input")
    assert not any(x["name"] == "typo" for x in cli(unknown, "space"))
    for project in (a, b):
        cli(project, "space", "create", project.name)
        cli(project, "space", "bind", project.name)
    note = cli(a, "create", "SharedFixture", "--agent", "--file", "-", body="# SharedFixture")
    assert note["owner"] == "user" and note["space_reason"] == "project_binding"
    common = cli(a, "add", "-", "-s", "default", body="# ProjectGeneral")
    assert common["space"] == "default" and common["owner"] == "user"
    cli(a, "add", "-", "--owner", "all", body="invalid", error="invalid_input")
    with session(DK, "mcp") as client:
        def invoke(name, **params):
            return rpc(client, "tools/call", dict(name=name, arguments=params), 20)

        def target(project):
            ident = cli(project, "status", "--project")["key"]
            data = invoke("list_spaces", project=ident)["structuredContent"]
            if project == unknown:
                assert "suggested_space" not in data
                return {}
            assert data["suggested_space"] == project.name
            row = next(s for s in data["items"] if s["space"] == project.name)
            return dict(project=ident, space=project.name, space_revision=row["revision"])

        first, second = target(a), target(b)
        for location in (first, second):
            receipt = call(client, "propose_knowledge", value_assessment=ASSESSMENT, **location, owner="agent", content="# SharedFixture")
            assert receipt["owner"] == "agent" and receipt["space"] == location["space"]
            assert receipt["space_reason"] == "project_binding" and receipt["id"] != note["id"]
        # A later explicit save must not reuse or transfer an automatic note.
        auto = call(client, "propose_knowledge", value_assessment=ASSESSMENT, **second, content="# SharedFixture")
        assert auto["owner"] == "agent" and auto["action"] == "duplicate"
        requested = call(client, "propose_knowledge", **second, owner="user", content="# SharedFixture")
        assert "value_level" not in requested
        assert requested["owner"] == "user" and requested["origin"] == "agent"
        assert requested["id"] != auto["id"] and requested["action"] == "created"
        assert call(client, "propose_knowledge", **second, owner="user", content="# SharedFixture")["id"] == requested["id"]
        edit = dict(space=second["space"], id=requested["id"], revision=requested["revision"],
                    content="# SharedFixture\nUser correction")
        assert invoke("propose_update", **edit, owner="agent")["isError"]
        assert call(client, "propose_update", **edit)["owner"] == "user"
        assert call(client, "get_knowledge", space=second["space"], id=auto["id"])["content"] == "# SharedFixture"
        target(unknown)
        for bad in (dict(first, space="default"), dict(first, project=second["project"]),
                    dict(first, space_revision="0" * 64), dict(first, owner="all"), dict(first, owner=None)):
            assert invoke("propose_knowledge", value_assessment=ASSESSMENT, content="denied", **bad)["isError"]
        assert invoke("list_spaces", project="/tmp")["isError"]
        for name in ("list_knowledge", "get_context", "search_knowledge"):
            assert invoke(name, owner="other", space="alpha")["isError"]
        assert len(call(client, "list_knowledge", owner="agent", space="alpha")) == 1
        refs = call(client, "get_context", query="SharedFixture", owner="agent")["sources"]
        assert {r["source"] for r in refs} == {"space=alpha", "space=beta"}
        assert all(r["owner"] == "agent" for r in refs)
        assert invoke("get_knowledge", **dict(refs[0], owner="user"))["isError"]
        cli(a, "space", "unbind")
        assert invoke("propose_knowledge", value_assessment=ASSESSMENT, content="unbound", **first)["isError"]
        cli(a, "add", "-", body="unbound", error="space_required")
    assert [x["owner"] for x in cli(b, "ls", "-s", "alpha")] == ["user"]
    assert len(cli(a, "list", "-s", "alpha", "--owner", "all")) == 2
    assert len(cli(b, "search", "SharedFixture", "--owner", "agent", "--keyword", "-s", "alpha")) == 1
    assert not cli(a, "search", "SharedFixture", "--keyword", "-s", "default")
    print("Project selection, delegated writes, owner filters and stale bindings passed")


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
        value_workflow()
        stdio_workflow()
        policy_workflow()
        workflow()
        privacy_workflow()
        privacy_corpus()
        management_workflow()
        memory_recheck()
        project_workflow()
        versioned_memory()
        clients(args.clients)
