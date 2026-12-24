#!/usr/bin/env python3
"""Builds a JustAI release for every supported Echo.

A release is TECHO5's own system for each device (base.json names the releases it is taken from) with
JustAI's daemon in place of TECHO5's, and a manifest over all of them signed with JustAI's key. The kernel,
the drivers and the start-up scripts are TECHO5's, unchanged, as its authors tested them.

  release.py --version v1.0.0 --key release.key --out dist            all devices
  release.py --version v1.0.0 --key release.key --out dist --only arm-athena

The files are published with `gh release create`; .github/workflows/release.yml does all of it for a tag.
"""
import argparse
import gzip
import hashlib
import io
import json
import os
import re
import subprocess
import sys
import tarfile
import time
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
sys.path.insert(0, os.path.join(ROOT, 'tools'))
import techo5lib as t5  # noqa: E402

REPO = 'JustLABv1/justai-echo'
PKG = 'github.com/HuskerMinion/techo5/echod/internal/layout'
# Every daemon: its name in a release, the architecture and the build tags.
BUILDS = {
    'echod-arm': ('arm', ''),
    'echod-arm-spot': ('arm', 'spot'),
    'echod-arm-dot': ('arm', 'dot'),
    'echod-arm-donut': ('arm', 'dot,donut'),
    'echod-arm-cannoli': ('arm', 'dot,cannoli'),
    'echod-arm-brownie': ('arm', 'dot,cannoli,brownie'),
    'echod-arm-laser': ('arm', 'dot,cannoli,brownie,laser'),
    'echod-arm64-churro': ('arm64', 'dot,cannoli,churro'),
}
DAEMONS = ('usr/local/bin/techo5', 'usr/local/bin/echod')
# How long devices believe a manifest: long enough for a quiet year, not for ever.
EXPIRES = '%dh' % (400 * 24)


def run(*cmd, **kw):
    subprocess.run(cmd, check=True, **kw)


def out_of(*cmd):
    return subprocess.run(cmd, check=True, cwd=ROOT, capture_output=True, text=True).stdout.strip()


def build(name, version, out):
    arch, tags = BUILDS[name]
    path = os.path.join(out, name)
    env = dict(os.environ, GOOS='linux', GOARCH=arch, CGO_ENABLED='0')
    if arch == 'arm':
        env['GOARM'] = '7'
    date = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime(int(out_of('git', 'log', '-1', '--format=%ct'))))
    flags = "-s -w -X '%s.Version=%s' -X '%s.GitCommit=%s' -X '%s.BuildDate=%s'" % (
        PKG, version, PKG, out_of('git', 'rev-parse', '--short', 'HEAD'), PKG, date)
    run('go', 'build', '-tags', tags, '-trimpath', '-ldflags', flags, '-o', path, './cmd/echod',
        cwd=os.path.join(ROOT, 'echod'), env=env)
    return path


def base_manifest(base):
    """TECHO5's manifest for the release named in base.json, believed only with TECHO5's signature."""
    url = 'https://github.com/%s/releases/download/%s/manifest.json' % (base['repo'], base['tag'])
    raw = t5.fetch(url)
    t5.verify_manifest(raw, t5.fetch(url + '.sig'))
    return json.loads(raw)


def stamp(text, version):
    """/etc/techo5-release with JustAI's version in place of TECHO5's: the updater and slotctl read it."""
    new, n = re.subn(r'^(techo5(?: rootfs|-\w+)) (v\S+)', lambda m: '%s %s' % (m[1], version), text, count=1)
    if not n:
        t5.fail('unexpected etc/techo5-release: %r' % text[:80])
    return re.sub(r', daemon .*', ', JustAI %s' % version, new)


def repack(src, dst, daemon, key, version, base):
    """src with JustAI's daemon in place of its own, and nothing else changed but what names the release."""
    swapped, stamped = [], []
    with tarfile.open(src, 'r:gz') as old, open(dst, 'wb') as raw, \
            gzip.GzipFile(filename='', mode='wb', fileobj=raw, compresslevel=9, mtime=0) as z, \
            tarfile.open(fileobj=z, mode='w|', format=tarfile.GNU_FORMAT) as new:
        dot = ''
        for m in old:
            name = m.name[2:] if m.name.startswith('./') else m.name
            if m.name.startswith('./'):
                dot = './'
            if name in DAEMONS:
                if not m.isreg():
                    t5.fail('%s in %s is not a file' % (name, src))
                m.size = os.path.getsize(daemon)
                with open(daemon, 'rb') as f:
                    new.addfile(m, f)
                swapped.append(name)
                continue
            if name == 'etc/techo5-release':
                text = stamp(old.extractfile(m).read().decode(), version).encode()
                m.size = len(text)
                new.addfile(m, io.BytesIO(text))
                # What this system is, for install.sh and whoever looks.
                about = ('KEY=%s\nVERSION=%s\nBASE=%s %s\n' % (key, version, base['repo'], base['tag'])).encode()
                extra = tarfile.TarInfo(dot + 'etc/justai-release')
                extra.size, extra.mtime, extra.mode = len(about), m.mtime, 0o644
                new.addfile(extra, io.BytesIO(about))
                stamped.append(name)
                continue
            new.addfile(m, old.extractfile(m) if m.isreg() else None)
    if len(swapped) != 1 or len(stamped) != 1:
        t5.fail('%s: %d daemons and %d release files, not one of each' % (src, len(swapped), len(stamped)))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--version', required=True)
    p.add_argument('--key', required=True, help="the file with JustAI's signing key")
    p.add_argument('--out', required=True)
    p.add_argument('--cache', help='where TECHO5\'s systems are kept between runs')
    p.add_argument('--only', action='append', default=[], metavar='KEY', help='only this device, as base.json names it')
    p.add_argument('--notes', default='')
    a = p.parse_args()
    if not re.fullmatch(r'v\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?', a.version):
        t5.fail('the version is vX.Y.Z')
    out = os.path.abspath(a.out)
    cache = os.path.abspath(a.cache or os.path.join(out, 'base'))
    os.makedirs(out, exist_ok=True)
    os.makedirs(cache, exist_ok=True)
    with open(os.path.join(HERE, 'base.json')) as f:
        bases = json.load(f)
    todo = [(base, key, daemon) for base in bases.values() for key, daemon in base['rootfs'].items()
            if not a.only or key in a.only]
    if not todo:
        t5.fail('no such device: %s' % ', '.join(a.only))

    for name in sorted({daemon for _, _, daemon in todo}):
        t5.step('building ' + name)
        build(name, a.version, out)

    manifests = {}
    jobs = []
    for base, key, daemon in todo:
        if base['tag'] not in manifests:
            manifests[base['tag']] = base_manifest(base)
        want = manifests[base['tag']]['rootfs'][key]
        src = os.path.join(cache, '%s-%s.tar.gz' % (key, base['tag']))
        if not (os.path.exists(src) and t5.hash_file(src) == want['sha256']):
            t5.step('fetching %s %s' % (key, base['tag']))
            t5.download_checked(want['url'], src, want['sha256'])
        dst = os.path.join(out, 'justai-rootfs-%s-%s.tar.gz' % (key, a.version))
        jobs.append((src, dst, os.path.join(out, daemon), key, a.version, base))
    t5.step('packing %d systems' % len(jobs))
    with ThreadPoolExecutor(max_workers=min(4, os.cpu_count() or 1)) as pool:
        for f in [pool.submit(repack, *job) for job in jobs]:
            f.result()

    t5.step('writing the manifest')
    manifest = os.path.join(out, 'manifest.json')
    cmd = ['go', 'run', './cmd/mkmanifest', '-version', a.version, '-title', 'JustAI ' + a.version, '-notes', a.notes,
           '-from', 'https://github.com/%s/releases/download/%s' % (REPO, a.version),
           '-release-url', 'https://github.com/%s/releases/tag/%s' % (REPO, a.version),
           '-expires', EXPIRES, '-out', manifest, '-sign-key', os.path.abspath(a.key)]
    for name in sorted({daemon for _, _, daemon in todo}):
        cmd += ['-' + name[len('echod-'):], os.path.join(out, name)]
    for _, dst, _, key, _, _ in jobs:
        cmd += ['-rootfs', '%s=%s' % (key, dst)]
    run(*cmd, cwd=os.path.join(ROOT, 'echod'))

    names = sorted(f for f in os.listdir(out) if f.startswith(('echod-', 'justai-rootfs-', 'manifest.json')))
    with open(os.path.join(out, 'SHA256SUMS'), 'w') as f:
        for name in names:
            f.write('%s  %s\n' % (hashlib.sha256(open(os.path.join(out, name), 'rb').read()).hexdigest(), name))
    for name in names:
        t5.note('%s  %.1f MB' % (name, os.path.getsize(os.path.join(out, name)) / 1e6))


if __name__ == '__main__':
    t5.run_main(main)
