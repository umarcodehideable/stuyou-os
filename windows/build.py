"""Builds stuyou-os.exe and the installer. Needs Go and LLVM (llvm-rc, llvm-cvtres). Licence: GPL-3.0-or-later

  python3 build.py            Cloud saving is off, unless you set your own project in ../index.html
  python3 build.py official   Stuyou's own release: Cloud saving uses Stuyou's server, and it updates itself
"""
import hashlib, os, re, shutil, subprocess, sys
from pathlib import Path

here = Path(__file__).resolve().parent
out = here.parent / "apps" / "stuyou-os"
out.mkdir(parents=True, exist_ok=True)
page = (here.parent / "index.html").read_text("utf-8").replace("Start Stuyou OS.bat", "Stuyou OS.exe")
flags = "-H=windowsgui -s -w -X main.version=" + re.search(r"VERSION='(\d+\.\d+\.\d+)'", page)[1]
if "official" in sys.argv:
    flags += " -X main.updateSite=https://stuyou-os.vercel.app/apps/stuyou-os/"
    only_site = "location.hostname==='stuyou-os.vercel.app'?"
    assert page.count(only_site) == 1
    page = page.replace(only_site, "true?")
(here / "app" / "index.html").write_text(page, "utf-8")
env = {**os.environ, "GOOS": "windows", "GOARCH": "amd64", "CGO_ENABLED": "0"}


def tool(name):
    found = shutil.which(name) or next((str(p) for p in sorted(Path("/usr/lib").glob(f"llvm-*/bin/{name}"))), None)
    return found or sys.exit(f"{name} is missing. Install LLVM.")


for folder, name in (("app", "stuyou-os.exe"), ("setup", "stuyou-os-setup.exe")):
    d = here / folder
    subprocess.run([tool("llvm-rc"), "/FO", "app.res", "app.rc"], cwd=d, check=True)
    subprocess.run([tool("llvm-cvtres"), "/MACHINE:X64", "/OUT:rsrc_windows_amd64.syso", "app.res"], cwd=d, check=True)
    subprocess.run(["go", "build", "-trimpath", "-ldflags", flags if folder == "app" else "-H=windowsgui -s -w", "-o", str(out / name), "."], cwd=d, env=env, check=True)
app = out / "stuyou-os.exe"
(out / "stuyou-os.exe.sha256").write_text(hashlib.sha256(app.read_bytes()).hexdigest() + "  stuyou-os.exe\n")
print("Built", *(f"{p.name} ({p.stat().st_size:,} bytes)" for p in sorted(out.iterdir())))
