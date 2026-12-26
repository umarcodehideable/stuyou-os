"""Makes a new release of Stuyou OS, which every copy then installs by itself. Licence: GPL-3.0-or-later

  1. Raise VERSION in index.html (for example 0.2.0 to 0.2.1).
  2. python3 release.py path/to/private-key.pem
  3. Commit and push. The website gives the update to everyone.

Never put the private key in this repository. Needs Go, LLVM and the Python package "cryptography".
"""
import base64, hashlib, json, re, subprocess, sys
from pathlib import Path
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import padding

here = Path(__file__).resolve().parent
out = here / "apps" / "stuyou-os"
key = serialization.load_pem_private_key(Path(sys.argv[1]).read_bytes(), None)
pem = key.public_key().public_bytes(serialization.Encoding.PEM, serialization.PublicFormat.SubjectPublicKeyInfo)
if pem != (here / "windows/app/update_key.pem").read_bytes():
    sys.exit("This is not the key that the installed copies trust.")
version = re.search(r"VERSION='(\d+\.\d+\.\d+)'", (here / "index.html").read_text("utf-8"))[1]
subprocess.run([sys.executable, here / "windows/build.py", "official"], check=True)
page = subprocess.run(["bash", here / "android/page.sh", "updates"], check=True, capture_output=True).stdout
(out / "phone-page.txt").write_bytes(page)


def about(b):
    return {"sha256": hashlib.sha256(b).hexdigest(), "size": len(b)}


data = json.dumps({"version": version, "exe": about((out / "stuyou-os.exe").read_bytes()), "page": about(page)})
sig = key.sign(b"stuyou-os-update\n" + data.encode(), padding.PKCS1v15(), hashes.SHA256())
(out / "update.json").write_text(json.dumps({"data": data, "sig": base64.b64encode(sig).decode()}) + "\n")
print("Release", version, "is ready. Commit and push it.")
