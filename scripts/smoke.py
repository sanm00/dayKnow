"""Exercise the installed CLI and MCP server against a temporary library."""
import json
import os
import subprocess
import sys
import tempfile

with tempfile.TemporaryDirectory() as home:
    os.environ["DAYKNOW_HOME"] = home
    binary = sys.argv[1]
    def run(*args, body=None):
        out = subprocess.run([binary, *args, "--json"], text=True, input=body,
                             capture_output=True, check=True, timeout=15)
        return json.loads(out.stdout)["data"]

    run("init")
    draft = run("new", "Test", "--file", "-", body="test")
    run("edit", draft["id"], "--draft", "--file", "-", body="updated")
    assert run("review", draft["id"])["content"] == "updated"
    with subprocess.Popen([binary, "mcp"], text=True, stdin=subprocess.PIPE,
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
        assert {item["name"] for item in tools} == {
            "get_context", "list_knowledge", "get_knowledge", "search_knowledge",
            "propose_knowledge", "propose_update"}
        result = send("tools/call", dict(name="propose_knowledge",
                      arguments=dict(content="MCP draft")), 3)
        assert not result.get("isError"), result
        assert run("search", "MCP") == []
        assert len(run("review")) == 2
        p.stdin.close()
        assert p.wait(timeout=5) == 0
    print("CLI and MCP smoke test passed")
