"""Exercise the installed CLI and MCP server against a temporary library."""
import json
import os
import subprocess
import sys
from pathlib import Path
import tempfile

with tempfile.TemporaryDirectory() as home:
    os.environ["DAYKNOW_HOME"] = home
    binary = sys.argv[1]
    def run(*args, body=None):
        out = subprocess.run([binary, *args, "--json"], text=True, input=body,
                             capture_output=True, check=True, timeout=15)
        return json.loads(out.stdout)["data"]

    run("init")
    assert run("config", "review.mode") == "smart"
    assert run("status")["review_mode"] == "smart"
    assert run("status")["embedding_mode"] == "smart"
    assert run("config", "index.embedding.async") is True
    assert run("config", "index.embedding.retry") == 3
    assert run("config", "index.embedding.mode", "manual") == "manual"
    assert run("config", "index.embedding.mode", "smart") == "smart"
    assert run("stats", "--vectors")["failed_chunks"] == 0
    assert run("config", "review.mode", "manual") == "manual"
    assert run("config", "limit", "17") == 17
    aliases = [["编排", "orchestration"]]
    assert run("config", "search.synonyms", json.dumps(aliases)) == aliases
    run("init")
    assert run("config")["limit"] == 17
    assert run("config", "search.synonyms") == aliases
    assert run("config", "search.synonyms", "[]") == []
    assert run("config", "limit", "10") == 10
    assert run("status")["totals"]["published"] == 0
    assert "FTS5" in run("doctor")
    assert run("sync", "--global", "--dry-run") == []
    assert run("duplicates") == []
    assert run("config", "search.snippet_length", "80") == 80
    assert run("config", "display.color", "never") == "never"
    assert run("config", "agent.tokens") == 2000
    assert run("stats", "--usage")["/embeddings"]["requests"] == 0
    assert run("stats", "--usage")["/embeddings"]["token_status"] == "no_requests"
    assert run("search","test","--auto","--cache")==[]
    assert run("stats","--cache")["entries"]==0
    assert run("stats","--usage","--embed-price","1")["/embeddings"]["estimated_reported_cost"] is None
    run("cache","clear")
    assert run("config", "search.mode") == "smart"
    assert run("config", "search.smart.minimum_similarity") == 0.4
    assert run("config", "search.smart.auto_rerank") is True
    assert run("config", "search.smart.confidence_threshold") == 0.85
    for flags in ([], ["--cache"], ["--mode", "smart"], ["--smart", "--cache"], ["--use-policy"],
                  ["--keyword"], ["--mode", "keyword"], ["--exact"], ["--use-policy=false"]):
        reply = json.loads(subprocess.check_output(
            [binary, "search", "test", *flags, "--explain", "--json"], timeout=15))
        meta = reply["meta"]
        assert reply["mode"] == "keyword" and not meta["degraded"]
        if flags not in (["--keyword"], ["--mode", "keyword"], ["--exact"], ["--use-policy=false"]):
            assert meta["requested_mode"] == "smart"
            assert meta["decision"]["reason"] == "remote_disabled"
            assert meta["decision"]["embedding_requests"] == 0
        else:
            assert meta["requested_mode"] == "keyword" and "decision" not in meta
    for mode in ("auto", "vector", "hybrid", "rerank"):
        assert run("config", "search.mode", mode) == mode
        for flags in ([], ["--mode", mode]):
            reply = json.loads(subprocess.check_output(
                [binary, "search", "test", *flags, "--json"], timeout=15))
            assert reply["meta"]["requested_mode"] == ("reranked" if mode == "rerank" else mode)
    assert run("config", "search.mode", "keyword") == "keyword"
    for invalid in (["cache","clear","--personal"],["search","q","--auto","--exact"],
                    ["search","q","--keyword","--cache"],["stats","--cache","--global"]):
        assert subprocess.run([binary,*invalid,"--json"],capture_output=True).returncode==2
    assert run("stats", "--tags") == run("stats", "--types") == {}
    assert run("stats", "--vectors")["pending_chunks"] == 0
    assert run("context", "--task", "abc", "--commit", "123", "--limit", "1")["markdown"] == ""
    assert run("export", home + "/preview", "--format", "json", "--dry-run") == 0
    assert not Path(home, "preview").exists()
    for invalid in (["index", "--failed"], ["stats", "--usage", "--personal"],
                    ["search", "test", "--use-policy", "--exact"],
                    ["search", "test", "--smart", "--exact"],
                    ["search", "test", "--mode", "smart", "--auto"],
                    ["config", "search.smart.minimum_similarity", "1.01"],
                    ["config", "search.smart.confidence_threshold", "NaN"],
                    ["config", "search.smart.auto_rerank", "maybe"],
                    ["config", "search.snippet_length", "0"]):
        assert subprocess.run([binary, *invalid, "--json"], capture_output=True).returncode == 2
    assert run("config", "remote.api_key_env", "DK_MISSING_TEST_KEY") == "DK_MISSING_TEST_KEY"
    os.environ.pop("DK_MISSING_TEST_KEY", None)
    assert run("config", "remote.enabled", "true")
    assert subprocess.run([binary, "doctor", "--json"],capture_output=True).returncode
    fixture = "synthetic-smoke-key"
    auth_path = Path(home, "auth.json")
    assert run("auth", "status")["source"] == "none"
    for invalid, body in [
        (["login", fixture], None), (["login"], fixture),
        (["login", "--stdin"], ""), (["login", "--stdin"], fixture + "\nextra"),
        (["login", "--stdin", "--global"], fixture), (["status", "--stdin"], fixture),
    ]:
        proc = subprocess.run([binary, "auth", *invalid, "--json"], text=True, input=body,
                              capture_output=True, timeout=15)
        assert proc.returncode and fixture not in proc.stdout + proc.stderr
        assert not auth_path.exists()
    result = run("auth", "login", "--stdin", body=fixture + "\r\n")
    assert result["source"] == "file" and result["file_status"] == "ready"
    assert auth_path.stat().st_mode & 0o777 == 0o600
    assert run("auth", "status")["source"] == "file"
    assert fixture not in repr((result, run("config"), run("doctor"), run("status"), run("auth","status")))
    os.environ["DK_MISSING_TEST_KEY"] = "synthetic-override"
    assert run("auth", "status")["source"] == "environment"
    assert run("auth", "logout")["source"] == "environment"
    assert not auth_path.exists()
    os.environ.pop("DK_MISSING_TEST_KEY")
    assert run("auth", "logout")["source"] == "none"
    assert not run("config", "remote.enabled", "false")
    run("config", "remote.api_key_env", "MOARK_API_KEY")
    assert not run("stats", "-space", "test")["space_authorized"]
    for flags in (["-space", "test", "--embed"], ["--global", "--embed"],
                  ["-space", "test", "-space", "other", "--embed"], []):
        result = subprocess.run([binary, "authorize", *flags, "--json"],
                                capture_output=True, text=True, timeout=15)
        assert result.returncode == 2 and not json.loads(result.stdout)["ok"]

    for flags in (["doctor", "--remote"], ["index", "--workers", "4"],
                  ["index", "--embed", "--workers", "0"],
                  ["index", "--embed", "--retry=6"]):
        failure = subprocess.run([binary, *flags, "--json"], capture_output=True,
                                 text=True, timeout=15)
        assert failure.returncode and not json.loads(failure.stdout)["ok"]
    run("space", "create", "first")
    draft = run("new", "Test", "-space", "first", "--file", "-", body="test")
    assert draft["review_required"] is True and draft["next_action"] == "await_human_review"
    run("-space", "first", "edit", draft["id"], "--draft", "--file", "-", body="updated")
    assert run("review", "--space", "first", draft["id"])["content"] == "updated"
    assert run("config", "agent.retrieval") == "smart"
    assert run("context", "hidden", "--use-policy")["decision"]["reason"] == "remote_disabled"
    assert run("config","agent.retrieval","rerank")=="rerank"
    assert "warnings" not in run("context","hidden")
    assert run("context","hidden","--use-policy")["warnings"]==["vector_unavailable"]
    for args in (["config","agent.retrieval","invalid"],["context","hidden","--hybrid","--use-policy"]):
        assert subprocess.run([binary,*args,"--json"],capture_output=True).returncode==2
    space = "smoke-target"
    run("space", "create", space)
    for extra in ([], ["-space", "first", "--default","--allow-hybrid","--allow-rerank"]):
        with subprocess.Popen([binary, "mcp", "-space", space, *extra], text=True, stdin=subprocess.PIPE,
                              stdout=subprocess.PIPE) as p:
            def send(method, params, ident=None):
                msg = dict(jsonrpc="2.0", method=method, params=params)
                if ident is not None:
                    msg["id"] = ident
                print(json.dumps(msg), file=p.stdin, flush=True)
                if ident is not None:
                    return json.loads(p.stdout.readline())["result"]
            send("initialize", dict(protocolVersion="2025-03-26", capabilities={},
                                    clientInfo=dict(name="smoke", version="1")), 1)
            send("notifications/initialized", {})
            tools = send("tools/list", {}, 2)["tools"]
            names = {item["name"] for item in tools}
            reads = {"check_task_reviews", "get_links", "get_context", "list_knowledge", "get_knowledge", "search_knowledge"}
            for i, args in enumerate([dict(query=123),dict(query=" "),dict(tokens=1.5),
                                      dict(budget="bad"),dict(files=["main.go",False])]):
                invalid = send("tools/call", dict(name="get_context",arguments=args), 80+i)
                assert invalid.get("isError"), invalid
            brief = send("tools/call", dict(name="get_context",
                         arguments=dict(files=["main.go"], tokens=80, budget=200)), 4)
            assert not brief.get("isError"), brief
            search = send("tools/call", dict(name="search_knowledge",
                          arguments=dict(query="hidden", limit=3)), 5)
            assert not search.get("isError"), search
            for i,name in enumerate(["get_context","search_knowledge"]):
                scoped=send("tools/call",dict(name=name, arguments=dict(query="hidden",task="T42",limit=1)),40+i)
                assert not scoped.get("isError"), scoped
                invalid=send("tools/call",dict(name=name, arguments=dict(query="hidden",task=123)),50+i)
                assert invalid.get("isError"),invalid
            for i,name in enumerate(["get_context","search_knowledge"]):
                hybrid = send("tools/call", dict(name=name, arguments=dict(query="hidden", hybrid=True, rerank=True)), 6+i)
                if extra:
                    assert not hybrid.get("isError"), hybrid
                    data = json.loads(hybrid["content"][0]["text"])
                    assert data["mode"]=="keyword" and "vector_unavailable" in data["warnings"]
                else:
                    assert hybrid.get("isError"), hybrid
                policy = send("tools/call", dict(name=name, arguments=dict(query="hidden", use_policy=True)), 20+i)
                assert bool(policy.get("isError")) == (not extra), policy
                if extra:
                    assert json.loads(policy["content"][0]["text"])["mode"] == "keyword"
                mixed = send("tools/call", dict(name=name, arguments=dict(query="hidden", use_policy=True, hybrid=True)), 30+i)
                assert mixed.get("isError"), mixed
            if extra:
                assert names == reads
                p.stdin.close()
                assert p.wait(timeout=5) == 0
                continue
            assert names == reads | {"propose_knowledge", "propose_update", "defer_recheck"}
            assessment = dict(scenario="Choose lock order on a later migration", reuse="recurring", gain="non_obvious",
                              impact="decision", durability="lasting", evidence="verified")
            result = send("tools/call", dict(name="propose_knowledge",
                          arguments=dict(value_assessment=assessment,content="MCP draft",task="T42",tags=["review"],files=["main.go"],type="solution")), 3)
            assert not result.get("isError"), result
            draft=json.loads(result["content"][0]["text"])
            assert draft["owner"] == "agent"
            assert draft["task"]=="T42" and draft["files"]==["main.go"] and draft["tags"]==["review"]
            retry=send("tools/call",dict(name="propose_knowledge",arguments=dict(value_assessment=assessment,content="MCP draft",task="T42")),60)
            assert json.loads(retry["content"][0]["text"])["id"]==draft["id"]
            assert run("search", "MCP", "--owner", "all") == []
            assert len(run("review")) == 2
            assert len(run("-space", space, "review")) == 1
            p.stdin.close()
            assert p.wait(timeout=5) == 0
    with tempfile.TemporaryDirectory() as root:
        source = Path(root)
        (source / "nested").mkdir()
        (source / "nested" / "note.md").write_text("# Import test", encoding="utf-8")
        (source / "second.md").write_text("# Import test", encoding="utf-8")
        args = ["import", root, "--default", "--tags", "test"]
        preview = run(*args, "--dry-run")
        assert preview["created"] == 1 and preview["skipped"] == 1
        assert all("review_required" not in i for i in preview["items"])
        assert not run("review", "--default")
        (source / "invalid.md").write_bytes(b"")
        result = subprocess.run([binary, *args, "--json"], text=True,
                                capture_output=True, timeout=15)
        response = json.loads(result.stdout)
        assert result.returncode == 1 and not response["ok"]
        assert response["error"]["code"] == "import_failed"
        assert response["data"]["failed"] == response["data"]["created"] == 1
        (source / "invalid.md").write_text("# Fixed", encoding="utf-8")
        assert run(*args)["created"] == 1
        retry = run(*args)
        assert retry["skipped"] == 3
        assert all(i["review_required"] and i["status"] == "draft" for i in retry["items"])
        assert len(run("review", "--default")) == 2
        assert not run("search", "Import", "--default")
    with tempfile.TemporaryDirectory(dir=".") as folder:
        note = Path(folder) / "input.md"
        note.write_text("# Project import", encoding="utf-8")
        args = ["import", os.path.relpath(note), "-space", space]
        assert run(*args, "--dry-run")["created"] == 1
        assert run(*args, "--embed", "--dry-run")["created"] == 1
        denied = subprocess.run([binary, *args, "--embed", "--json"],
                                capture_output=True, text=True, timeout=15)
        assert denied.returncode == 2 and not json.loads(denied.stdout)["ok"]
        assert run(*args, "--sync")["created"] == 1
        assert len(run("review", "-space", space)) == 2
        assert len(run("review")) == 5
        assert not run("review", "--space", "other")
        assert run("import", str(note), "--personal")["created"] == 1
        assert len(run("review", "--personal")) == 1
        assert len(run("review", "--global", "--personal")) == 6
        assert len(run("review", "--default", "--personal")) == 3
        assert len(run("review", "-space", space, "--personal")) == 3
        assert len(run("ls", "--draft", "--global")) == 4
        assert len(run("ls", "--draft", "--global", "--owner", "all")) == 5
        assert run("show", draft["id"][:8], "--draft")["id"] == draft["id"]
        assert len(run("space", "--personal")) == 1
        assert run("status", "--personal")["totals"]["drafts"] == 1
        assert run("stats", "--global", "--personal")["totals"]["drafts"] == 6
        for args2 in (["mcp","--personal"],["mcp","--allow-personal"],["ls","--global","--default"],["search","test","--vector","--hybrid"]):
            assert subprocess.run([binary,*args2,"--json"],capture_output=True,timeout=5).returncode == 2
        assert not run("search", "missing", "-space=web", "-space", "api", "--default")
        for scope in ("global", "personal"):
            fail = subprocess.run([binary, *args, "--scope", scope, "--json"],
                                  text=True, capture_output=True, timeout=15)
            assert fail.returncode == 2 and not json.loads(fail.stdout)["ok"]
        for flags in (["--global"], ["--scope", "project"], ["-space", ""],
                      ["-space", "web", "-space", "api"], ["-space", "web", "--global"]):
            fail = subprocess.run([binary, "import", str(note), *flags, "--json"],
                                  text=True, capture_output=True, timeout=15)
            assert fail.returncode == 2 and not json.loads(fail.stdout)["ok"]
        assert run("import", "-space", space, "--sync")["skipped"] == 1
        assert run("space", space)["drafts"] == 2
        run("space", "rename", space, "frontend")
        assert run("space", "frontend")["drafts"] == 2
        assert run("stats")["totals"]["drafts"] == 5
        assert run("status")["totals"]["drafts"] == 5
        assert not run("review", "-space", space)
        assert run("import", "-space", "frontend", "--sync")["skipped"] == 1
        backup, restored = Path(folder) / "backup", Path(folder) / "restored"
        run("backup", str(backup))
        run("restore", str(backup), str(restored))
        assert run("stats", "--home", str(restored)) == run("stats")
        assert len(run("review", "--home", str(restored), "--personal")) == 1
    print("CLI, import, spaces, backup and MCP smoke tests passed")

# Exercise default publication, protected writes, CLI-only recovery and
# a live policy switch in a separate, disposable library.
with tempfile.TemporaryDirectory() as home:
    os.environ["DAYKNOW_HOME"] = home
    run("init")
    first = run("add", "-", "--default", body="# Orange\nsynthetic")
    assert first["status"] == "published" and not first["review_required"]
    assert first["review_mode"] == "smart" and first["review_reason"] == "low_risk"
    assert run("add", "-", "--default", body="# Orange\nsynthetic")["id"] == first["id"]
    second = run("edit", first["id"], "--file", "-", body="# Orange\nsecond")
    assert second["status"] == "published"
    versions = run("history", first["id"])
    assert [r["revision"] for r in versions] == [second["revision"], first["revision"]]
    restored = run("rollback", first["id"], first["revision"], "--revision", second["revision"])
    assert restored["status"] == "published" and restored["revision"] != first["revision"]
    assert run("show", first["id"])["content"] == "# Orange\nsynthetic"
    proposed = run("edit", first["id"], "--agent", "--file", "-", body="# Orange\nagent change")
    assert proposed["review_reason"] == "maintained_note" and proposed["review_required"]
    assert run("show", first["id"])["revision"] == restored["revision"]
    flagged = run("add", "-", "--default", "--tags", "critical", body="# Flagged\nsynthetic")
    assert flagged["review_required"] and flagged["review_reason"] == "required_tag"
    assert run("config", "review.mode", "auto") == "auto"
    assert run("add", "-", "--default", "--tags", "critical", body="# New\nsynthetic")["status"] == "published"
    assert run("review", flagged["id"])["review_required"]
    assert len(run("review")) == 2
    print("Review policy, history and rollback passed")

# Exercise the documented Smart profile independently of installation defaults.
with tempfile.TemporaryDirectory() as home:
    os.environ["DAYKNOW_HOME"] = home
    example = Path(__file__).resolve().parents[1] / "examples" / "config.yaml"
    (Path(home) / "config.yaml").write_bytes(example.read_bytes())
    run("init")
    cfg = run("config")
    assert all(cfg[key] == "smart" for key in ("review.mode", "search.mode", "agent.retrieval"))
    assert cfg["search.smart.auto_rerank"] and not cfg["remote.enabled"]
    assert cfg["display.color"] == "auto" and cfg["agent.tokens"] == 2000
    run("space", "create", "fixture")
    note = run("add", "-", "-space", "fixture", "--agent", body="# Sample\n" + "文" * 800)
    assert note["status"] == "published"
    brief = run("context", "Sample", "-space", "fixture", "--use-policy", "--tokens", "80")
    assert brief["truncated"] and brief["estimated_tokens"] == 80
    assert brief["sources"][0]["id"] == note["id"]
    print("Smart example and context token limit passed")

with tempfile.TemporaryDirectory() as home:
    os.environ["DAYKNOW_HOME"] = home
    run("init")
    run("space", "create", "value")
    flags = ["add", "-", "-s", "value", "--agent", "--owner", "agent"]
    for extra in ([], ["--value-assessment", "null"], ["--value-assessment", "{}"]):
        response = subprocess.run([binary, *flags, *extra, "--json"], text=True, capture_output=True,
                                  input="# ValueFixture", timeout=15)
        assert response.returncode and json.loads(response.stdout)["error"]["code"] == "invalid_input"
    value = dict(scenario="Check recovery order on a later restore", reuse="rare", gain="non_obvious",
                 impact="serious_risk", durability="lasting", evidence="verified")
    skip = run(*flags, "--value-assessment", json.dumps(dict(value, gain="documented")), body="# ValueFixture")
    assert skip["status"] == "skipped" and skip["skip_reason"] == "already_documented"
    assert not run("review", "-s", "value") and not run("ls", "-s", "value", "--owner", "all")
    note = run(*flags, "--value-assessment", json.dumps(value), body="# ValueFixture")
    assert note["status"] == "published" and note["value_level"] == "high"
    assert run("show", note["id"], "-s", "value")["value_level"] == "high"
    print("CLI value assessment and no-write skips passed")
