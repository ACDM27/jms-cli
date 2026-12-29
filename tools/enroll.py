"""Offline pilot signing host only. Never distribute the signing key."""
import argparse
import base64
import json
import subprocess
import tempfile
from pathlib import Path
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

cli = argparse.ArgumentParser()
cli.add_argument('policy', type=Path)
cli.add_argument('known_hosts', type=Path)
cli.add_argument('output', type=Path)
cli.add_argument('--source', default='local')
cli.add_argument('--api', default='')
args = cli.parse_args()
pub = Ed25519PublicKey.from_public_bytes(base64.b64decode(Path('release.pub').read_bytes()))
raw = args.policy.read_bytes()
pub.verify(Path(str(args.policy) + '.sig').read_bytes(), raw)
p = json.loads(raw)
address, kind, key = args.known_hosts.read_text().strip().split()
if not address.startswith('[') or ']:' not in address or ',' in address:
    cli.error('Expected one verified [host]:port key')
host, port = address[1:].split(']:')
p.update(Gateway=f'{host}:{int(port)}', HostKey=kind + ' ' + key, API=args.api)
boot = {k: p[k] for k in ('Lark', 'LarkHash', 'Expires')}
boot['Source'] = args.source
out = args.output
out.mkdir(mode=0o700, exist_ok=True)
if len(p['Subject']) != 64 or any(c not in '0123456789abcdef' for c in p['Subject']):
    cli.error('Invalid subject')


def sign(path, value):
    data = json.dumps(value, separators=(',', ':')).encode()
    path.write_bytes(data)
    subprocess.run(['go', 'run', './tools/sign', str(path)], check=True)
    sig = Path(str(path) + '.sig').read_bytes()
    pub.verify(sig, data)
    return dict(Data=base64.b64encode(data).decode(), Signature=base64.b64encode(sig).decode())


with tempfile.TemporaryDirectory(dir=out) as tmp:
    bundle = sign(Path(tmp) / 'profile', p)
    sign(Path(tmp) / 'bootstrap.json', boot)
    for f in ['bootstrap.json', 'bootstrap.json.sig']:
        with (out / f).open('xb') as dst:
            dst.write((Path(tmp) / f).read_bytes())
    with (out / (p['Subject'] + '.bundle')).open('x') as dst:
        json.dump(bundle, dst)
