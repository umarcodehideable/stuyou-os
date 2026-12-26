"""Stuyou OS helper for Windows. Licence: GPL-3.0-or-later

Shows your real folders and installed programs inside Stuyou OS.
It answers only this computer (127.0.0.1) and only the Stuyou OS page.
It can look at files and open them. It cannot change or delete them.
"""
import http.client, json, mimetypes, os, secrets, shutil, stat, subprocess, sys, threading, webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

PORT = 47821
HOST = f"127.0.0.1:{PORT}"
URL = f"http://{HOST}/"
HERE = Path(__file__).resolve().parent
TOKEN = secrets.token_urlsafe(32)
WINDOWS = os.name == "nt"
# games that open in a clean window (the same ids are in GAMES in index.html)
SITES = {"syllabi": "https://www.syllabi.mv/games?play", "meeru": "https://play.meeruridergame.com/"}
programs = {}                  # id -> (name, windows app id)
scanned = threading.Event()


def find_folders():
    """The real places of Desktop, Documents and so on (also when OneDrive moved them)."""
    home, found = Path.home(), {}
    names = {"Desktop": "Desktop", "Documents": "Personal", "Pictures": "My Pictures",
             "Downloads": "{374DE290-123F-4565-9164-39C4925E467B}", "Music": "My Music", "Videos": "My Video"}
    for name, key in names.items():
        path = home / name
        if WINDOWS:
            import winreg
            try:
                with winreg.OpenKey(winreg.HKEY_CURRENT_USER,
                                    r"Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders") as k:
                    path = Path(os.path.expandvars(winreg.QueryValueEx(k, key)[0]))
            except OSError:
                pass
        if path.is_dir():
            found[name] = path.resolve()
    return found


FOLDERS = find_folders()


def scan_programs():
    """Ask Windows for the same list of apps that its own Start menu shows."""
    try:
        cmd = "[Console]::OutputEncoding=[Text.Encoding]::UTF8; ConvertTo-Json -Compress @(Get-StartApps | Select-Object Name,AppID)"
        out = subprocess.run(["powershell.exe", "-NoProfile", "-NonInteractive", "-Command", cmd],
                             capture_output=True, timeout=60, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0)).stdout
        items = json.loads(out.decode("utf-8-sig"))
        if isinstance(items, dict):
            items = [items]
        items = [i for i in items if i.get("Name") and i.get("AppID") and "uninstall" not in i["Name"].lower()]
        for n, i in enumerate(sorted(items, key=lambda i: i["Name"].lower())):
            programs[str(n)] = (i["Name"], i["AppID"])
        print(f"Found {len(programs)} programs.")
    except Exception as e:
        print("Could not read the list of programs:", e)
    scanned.set()


def launch_app(app_id):
    subprocess.Popen(["explorer.exe", "shell:AppsFolder\\" + app_id])


def open_path(path):
    os.startfile(str(path))


def real_path(root, parts):
    """Turn a request into a path, and refuse anything outside the allowed folders."""
    base = FOLDERS[root]
    if not isinstance(parts, list) or any(not isinstance(p, str) or p in ("", ".", "..") or any(c in p for c in '/\\:\0') for p in parts):
        raise PermissionError
    path = base.joinpath(*parts).resolve()
    if path != base and base not in path.parents:
        raise PermissionError
    return path


def visible(entry):
    if entry.name.startswith("."):
        return False
    try:
        bits = getattr(entry.stat(follow_symlinks=False), "st_file_attributes", 0)
    except OSError:
        return False
    return not bits & (stat.FILE_ATTRIBUTE_HIDDEN | stat.FILE_ATTRIBUTE_SYSTEM)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def reply(self, code, body, kind="application/json"):
        if not isinstance(body, bytes):
            body = json.dumps(body).encode()
        self.send_response(code)
        self.common(kind, len(body))
        self.wfile.write(body)

    def common(self, kind, size):
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(size))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Frame-Options", "DENY")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.end_headers()

    def do_GET(self):
        if self.headers.get("Host") != HOST:
            return self.reply(403, {"error": "Not allowed"})
        if self.path.split("?")[0] not in ("/", "/index.html"):
            return self.reply(404, {"error": "Not found"})
        page = (HERE / "index.html").read_text("utf-8")
        page = page.replace("<head>", f"<head><script>window.STUYOU_TOKEN={json.dumps(TOKEN)}</script>", 1)
        self.reply(200, page.encode(), "text/html; charset=utf-8")

    def do_POST(self):
        token = self.headers.get("X-Stuyou-Token", "")
        if (self.headers.get("Host") != HOST or self.headers.get("Origin") != URL[:-1]
                or not secrets.compare_digest(token.encode("latin-1", "replace"), TOKEN.encode()) or self.path != "/api"):
            return self.reply(403, {"error": "Not allowed"})
        try:
            size = int(self.headers.get("Content-Length", 0))
            if not 0 < size < 100_000:
                raise ValueError
            q = json.loads(self.rfile.read(size))
            do = q["do"]
            if do == "folders":
                return self.reply(200, list(FOLDERS))
            if do == "programs":
                scanned.wait(65)
                return self.reply(200, [{"id": k, "name": v[0]} for k, v in programs.items()])
            if do == "launch":
                launch_app(programs[q["id"]][1])
                return self.reply(200, {"ok": True})
            if do == "window":
                show(SITES[q["site"]], "--window-size=1100,760")
                return self.reply(200, {"ok": True})
            path = real_path(q["root"], q["parts"])
            if do == "list":
                with os.scandir(path) as it:
                    return self.reply(200, [{"name": e.name, "dir": e.is_dir()} for e in it if visible(e)])
            if do == "open":
                if not path.is_file():
                    raise FileNotFoundError
                open_path(path)
                return self.reply(200, {"ok": True})
            if do == "read":
                with open(path, "rb") as f:
                    self.send_response(200)
                    self.common(mimetypes.guess_type(path.name)[0] or "application/octet-stream", os.fstat(f.fileno()).st_size)
                    return shutil.copyfileobj(f, self.wfile)
            raise ValueError
        except (ConnectionError, BrokenPipeError):
            pass
        except PermissionError:
            self.reply(403, {"error": "That file or folder is not allowed."})
        except (KeyError, ValueError, TypeError):
            self.reply(400, {"error": "That request was not understood."})
        except OSError:
            self.reply(404, {"error": "Windows could not open that."})


class Server(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = not WINDOWS


def show(url=URL, size="--start-fullscreen"):
    """Open in its own window, without tabs or an address bar, or else in the normal browser."""
    for base in ("ProgramFiles(x86)", "ProgramFiles", "LocalAppData"):
        for rel in (r"Microsoft\Edge\Application\msedge.exe", r"Google\Chrome\Application\chrome.exe"):
            exe = Path(os.environ.get(base, "-")) / rel
            if exe.is_file():
                subprocess.Popen([str(exe), "--app=" + url, size])
                return
    webbrowser.open(url)


def already_running():
    try:
        c = http.client.HTTPConnection("127.0.0.1", PORT, timeout=3)
        c.request("GET", "/")
        return b"STUYOU_TOKEN=" in c.getresponse().read(4000)
    except OSError:
        return False


def main():
    if not WINDOWS:
        sys.exit("This helper is made for Windows.")
    if not (HERE / "index.html").is_file():
        sys.exit("index.html is missing. Put index.html in the same folder as this file.")
    if already_running():
        return show()
    try:
        server = Server(("127.0.0.1", PORT), Handler)
    except OSError:
        sys.exit(f"Another program is using port {PORT}. Restart the computer and try again.")
    threading.Thread(target=scan_programs, daemon=True).start()
    print("Stuyou OS is running. Keep this window open. Close it to stop.")
    print("In Stuyou OS, press F11 to turn full screen on or off.")
    show()
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
