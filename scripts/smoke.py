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
    assert run("config", "limit", "17") == 17
    run("init")
    assert run("config")["limit"] == 17
    assert run("config", "limit", "10") == 10
    assert run("status")["totals"]["published"] == 0
    assert "FTS5" in run("doctor")
    assert run("sync", "--global", "--dry-run") == []
    assert run("duplicates") == []
    assert run("config", "search.snippet_length", "80") == 80
    assert run("config", "display.color", "never") == "never"
    assert run("config", "agent.tokens") == 2000
    assert run("stats", "--usage")["/embeddings"]["requests"] == 0
    assert run("search","test","--auto","--cache")==[]
    assert run("stats","--cache")["entries"]==0
    assert run("stats","--usage","--embed-price","1")["/embeddings"]["estimated_reported_cost"] is None
    run("cache","clear")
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
                    ["config", "search.snippet_length", "0"]):
        assert subprocess.run([binary, *invalid, "--json"], capture_output=True).returncode == 2
    assert run("config", "remote.api_key_env", "DK_MISSING_TEST_KEY") == "DK_MISSING_TEST_KEY"
    os.environ.pop("DK_MISSING_TEST_KEY", None)
    assert run("config", "remote.enabled", "true")
    assert subprocess.run([binary, "doctor", "--json"],capture_output=True).returncode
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
    draft = run("new", "Test", "-space", "first", "--file", "-", body="test")
    run("-space", "first", "edit", draft["id"], "--draft", "--file", "-", body="updated")
    assert run("review", "--space", "first", draft["id"])["content"] == "updated"
    assert run("config","agent.retrieval")=="keyword"
    assert run("config","agent.retrieval","rerank")=="rerank"
    assert "warnings" not in run("context","hidden")
    assert run("context","hidden","--use-policy")["warnings"]==["vector_unavailable"]
    for args in (["config","agent.retrieval","invalid"],["context","hidden","--hybrid","--use-policy"]):
        assert subprocess.run([binary,*args,"--json"],capture_output=True).returncode==2
    space = "smoke-target"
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
            reads = {"get_links", "get_context", "list_knowledge", "get_knowledge", "search_knowledge"}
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
            assert names == reads | {"propose_knowledge", "propose_update"}
            result = send("tools/call", dict(name="propose_knowledge",
                          arguments=dict(content="MCP draft",task="T42",tags=["review"],files=["main.go"],type="solution")), 3)
            assert not result.get("isError"), result
            draft=json.loads(result["content"][0]["text"])
            assert draft["task"]=="T42" and draft["files"]==["main.go"] and draft["tags"]==["review"]
            retry=send("tools/call",dict(name="propose_knowledge",arguments=dict(content="MCP draft",task="T42")),60)
            assert json.loads(retry["content"][0]["text"])["id"]==draft["id"]
            assert run("search", "MCP") == []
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
        assert run(*args)["skipped"] == 3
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
        assert len(run("ls", "--draft", "--global")) == 5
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
