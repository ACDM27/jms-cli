"""Install the JMS binary for the current user from a signed GitHub release."""
import argparse
import hashlib
import os
from pathlib import Path
import platform
import re
import subprocess
import tempfile
import zipfile


def install(source, dest, version, target):
    name = 'jms.exe' if target.startswith('windows-') else 'jms'
    archive = f'jms-{version}-{target}.zip'
    sums = (source / 'SHA256SUMS.txt').read_text('ascii').splitlines()
    data = (source / archive).read_bytes()
    if hashlib.sha256(data).hexdigest() + '  ' + archive not in sums:
        raise SystemExit('SHA-256 mismatch')
    with tempfile.TemporaryDirectory() as stage:
        candidate = Path(stage) / archive
        candidate.write_bytes(data)
        subprocess.run(['gh', 'attestation', 'verify', str(candidate),
                        '--repo', 'ACDM27/jms-cli', '--bundle', str(source / 'provenance.json'),
                        '--signer-workflow', 'ACDM27/jms-cli/.github/workflows/release.yml',
                        '--source-ref', 'refs/tags/v' + version, '--deny-self-hosted-runners'], check=True)
    import io
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        binary = z.read(name)
    dest.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest) as tmp:
        path = Path(tmp) / name
        path.write_bytes(binary)
        path.chmod(0o755)
        if subprocess.check_output([str(path), 'version'], timeout=10).decode().strip() != version:
            raise SystemExit('Version mismatch')
        os.replace(path, dest / name)
    print('Installed:', dest / name)


if __name__ == '__main__':
    cli = argparse.ArgumentParser()
    cli.add_argument('--version', default='3.3.0-rc1')
    cli.add_argument('--prefix', type=Path, default=Path.home() / '.local' / 'bin')
    cli.add_argument('--local', type=Path)
    args = cli.parse_args()
    if not re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+(-rc[0-9]+)?', args.version):
        cli.error('Invalid version')
    arch = platform.machine().lower()
    arch = {'x86_64': 'amd64', 'aarch64': 'arm64'}.get(arch, arch)
    target = platform.system().lower() + '-' + arch
    if target not in ('windows-amd64', 'linux-amd64', 'linux-arm64', 'darwin-amd64', 'darwin-arm64'):
        cli.error('Unsupported platform: ' + target)
    with tempfile.TemporaryDirectory() as tmp:
        if not args.local:
            subprocess.run(['gh', 'release', 'download', 'v' + args.version,
                            '--repo', 'ACDM27/jms-cli', '--dir', tmp,
                            '-p', f'jms-{args.version}-{target}.zip', '-p', 'SHA256SUMS.txt', '-p', 'provenance.json'], check=True)
        install(args.local or Path(tmp), args.prefix.resolve(), args.version, target)
