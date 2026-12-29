"""Local MCP protocol smoke test. Optional live read-only check with an unlocked alias."""
import json, subprocess, sys
from pathlib import Path
p=subprocess.Popen([str(Path(sys.argv[1]).resolve()),"mcp","serve"],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True,encoding="utf8")
def send(x):
    print(json.dumps(dict(jsonrpc="2.0",**x)),file=p.stdin,flush=True)
def rpc(method,params):
    rpc.n+=1
    send(dict(id=rpc.n,method=method,params=params))
    while True:
        line=p.stdout.readline()
        assert line,"unexpected MCP EOF"
        reply=json.loads(line)
        if reply.get("id")==rpc.n:
            assert "result" in reply,reply
            return reply["result"]
rpc.n=0
def tool(name,err=False,**args):
    x=rpc("tools/call",dict(name="jms_"+name,arguments=args))
    assert bool(x.get("isError"))==err,x
    print(name, str(x.get("structuredContent",x.get("content")))[:340],flush=True)
    return x.get("structuredContent",{})
try:
    print(rpc("initialize",dict(protocolVersion="2025-06-18",capabilities={},clientInfo=dict(name="jms-smoke",version="1")))["serverInfo"],flush=True)
    send(dict(method="notifications/initialized"))
    tools=rpc("tools/list",{})["tools"]
    assert {x["name"] for x in tools}=={"jms_status","jms_assets","jms_actions","jms_run"}
    state=tool("status")
    assert "hostname" in tool("actions")["commands"]
    tool("run",True,target="wrong",command="hostname && uptime")
    tool("run",True,target="wrong",command="hostname")
    if len(sys.argv)>2:
        alias=sys.argv[2]
        assert state["status"]=="ready" or (state["status"]=="unlocked" and state["target"]==alias)
        assert tool("assets")["hosts"]
        assert tool("run",target=alias,command="hostname",timeout=75)["status"]=="ok"
    else:
        assert state["status"]=="locked"
        tool("assets",True)
finally:
    p.stdin.close()
    p.wait(timeout=10)
