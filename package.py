from pathlib import Path
import hashlib,subprocess,zipfile
def run(*cmd):
    return subprocess.check_output(cmd,text=True,encoding="utf8").strip()
d=Path("release")
d.mkdir(exist_ok=True)
notices=[]
for mod in ["std"]+sorted(set(run("go","list","-deps","-f","{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}{{end}}{{end}}",".").split())):
    root=run("go","env","GOROOT") if mod=="std" else run("go","list","-m","-f","{{.Dir}}",mod)
    notices.append(mod+"\n"+(Path(root)/"LICENSE").read_text(encoding="utf8"))
Path("NOTICE.txt").write_text("\n\n".join(notices),encoding="utf8")
checks=[]
for platform in ["windows-amd64","linux-amd64","linux-arm64","darwin-amd64","darwin-arm64","source"]:
    f=d/("jms-3.3.0-rc1-"+platform+".zip")
    files={n:n for n in ("LICENSE","SECURITY.md","README.md","GUIDE.md","AI.md","RELEASE.md","NOTICE.txt","release.pub","skills/jms-ops/SKILL.md","skills/jms-ops/agents/openai.yaml")}
    if platform=="source":
        files.update({n:n for n in ("main.go","readonly.go","readonly_test.go","onboard.go","onboard_test.go","ONBOARD.md","server/jms-read","ADMIN.md","policy.example.json","enterprise.go","approval.go","audit.go","enterprise_test.go","assets.go","assets_test.go","mcp.go","smoke.py","main_test.go","go.mod","go.sum","known_hosts","package.py","verify_release.py","build.ps1","ssh.go","session.go","verify.go","secure_windows.go","secure_unix.go","tools/enroll.py","tools/sign/main_windows.go")})
    elif platform=="windows-amd64": files["jms.exe"]="jms.exe"
    else:files["jms"]="jms-"+platform
    with zipfile.ZipFile(f,"w") as z:
        for name,src in files.items():
            info=zipfile.ZipInfo(name)
            info.create_system=3
            info.external_attr=(0o100755 if name in ("jms","jms.exe") else 0o100644)<<16
            z.writestr(info,Path(src).read_bytes(),compress_type=zipfile.ZIP_DEFLATED)
    with zipfile.ZipFile(f) as z:
        if z.testzip() or set(z.namelist())!=set(files):raise RuntimeError(f)
        for name,src in files.items():
            if z.read(name)!=Path(src).read_bytes():raise RuntimeError(name)
    checks.append(hashlib.sha256(f.read_bytes()).hexdigest()+"  "+f.name)
m=d/"SHA256SUMS.txt"
m.write_bytes(("\n".join(checks)+"\n").encode("ascii"))
subprocess.run(["go","run","./tools/sign",str(m)],check=True)
subprocess.run(["./jms.exe","verify",str(d)],check=True)
