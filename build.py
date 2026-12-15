import json, re, os, subprocess, zipfile, pathlib, hashlib
root = pathlib.Path(__file__).resolve().parent
os.chdir(root)
props = dict(line.split("=",1) for line in (root/"module/module.prop").read_text().splitlines() if "=" in line)
version = props["version"]
code = int(props["versionCode"])
repo = "https://github.com/luojisama/ShiroScheduler"
if (not re.fullmatch(r"[0-9]+[.][0-9]+[.][0-9]+", version)
    or not 0 < code < 2**31 or props["id"] != "shiro_scheduler"
    or props["updateJson"] != repo + "/releases/latest/download/update.json"):
    raise SystemExit("Invalid module metadata")
env = dict(os.environ, GOOS="android", GOARCH="arm64", CGO_ENABLED="0")
subprocess.run(["go","test","model.go","model_test.go","compat_test.go","usage.go","usage_test.go","background.go","background_test.go"],check=True)
subprocess.run(["go","build","-buildvcs=false","-trimpath","-ldflags=-s -w","-o","module/bin/shiroctl","."],env=env,check=True)
out = root/"dist"/f"ShiroScheduler-{version}.zip"
out.parent.mkdir(exist_ok=True)
with zipfile.ZipFile(out,"w",zipfile.ZIP_DEFLATED,compresslevel=9) as z:
    for p in sorted(pathlib.Path("module").rglob("*")):
        if not p.is_file(): continue
        name = p.relative_to("module").as_posix()
        data = p.read_bytes()
        if name != "bin/shiroctl": data = data.replace(b"\r\n",b"\n")
        info = zipfile.ZipInfo(name)
        info.create_system = 3
        info.external_attr = (0o100755 if name.endswith((".sh","update-binary","shiroctl")) else 0o100644)<<16
        z.writestr(info,data,zipfile.ZIP_DEFLATED)
digest = hashlib.sha256(out.read_bytes()).hexdigest()
base = f"{repo}/releases/download/v{version}/"
meta = dict(version=version, versionCode=code, zipUrl=base+out.name, changelog=base+"changelog.md")
(out.parent/"update.json").write_text(json.dumps(meta,indent=2)+"\n",encoding="utf-8")
(out.parent/"changelog.md").write_bytes((root/"CHANGELOG.md").read_bytes())
(out.parent/"SHA256SUMS").write_text(f"{digest}  {out.name}\n",encoding="ascii")
print(out,digest)
