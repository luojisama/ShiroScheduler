import os, subprocess, zipfile, pathlib, hashlib
root = pathlib.Path(__file__).resolve().parent
os.chdir(root)
env = dict(os.environ, GOOS="android", GOARCH="arm64", CGO_ENABLED="0")
subprocess.run(["go","test","model.go","model_test.go","compat_test.go","usage.go","usage_test.go"],check=True)
subprocess.run(["go","build","-buildvcs=false","-trimpath","-ldflags=-s -w","-o","module/bin/shiroctl","."],env=env,check=True)
out = root/"dist"/"ShiroScheduler-0.2.0.zip"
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
print(out,hashlib.sha256(out.read_bytes()).hexdigest())
