from pathlib import Path
import sys, base64, hashlib
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
PUB="tG+/sI7uiZcbCniBuBr50HO97s0K+zI5+FMoCeHvXuI="
if len(sys.argv)!=2:
    raise SystemExit("python verify_release.py <zip>")
p=Path(sys.argv[1])
m=p.parent/"SHA256SUMS.txt"
data=m.read_bytes()
Ed25519PublicKey.from_public_bytes(base64.b64decode(PUB)).verify(m.with_suffix(".txt.sig").read_bytes(),data)
expected=hashlib.sha256(p.read_bytes()).hexdigest()+"  "+p.name
if expected not in data.decode("ascii").splitlines():
    raise SystemExit("file not in signed checksums")
print("Signature and SHA-256 OK",p.name)
