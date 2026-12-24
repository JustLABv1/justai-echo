#!/usr/bin/env python3
"""install.sh, run against stand-ins: each Echo gets its own daemon, and nothing else gets one."""
import hashlib
import os
import stat
import subprocess
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(os.path.dirname(os.path.dirname(HERE)), 'install.sh')
SHOW = 'techo5 rootfs v1.6.87 built 2026-12-23T16:49Z, daemon echod version v1.6.87'


class Install(unittest.TestCase):
    def install(self, release, conf='', justai='', kernel='4.9.0', args=(), damaged=False, daemon=''):
        with tempfile.TemporaryDirectory() as d:
            for name in ('etc/techo5', 'run', 'bin', 'www'):
                os.makedirs(os.path.join(d, name))

            def put(name, text, run=False):
                path = os.path.join(d, name)
                with open(path, 'w') as f:
                    f.write(text)
                if run:
                    os.chmod(path, os.stat(path).st_mode | stat.S_IXUSR)
            if release:
                put('etc/techo5-release', release + '\n')
            put('etc/techo5/device.conf', conf)
            if justai:
                put('etc/justai-release', justai)
            sums = ''
            for key in ('arm', 'arm-spot', 'arm-dot', 'arm-donut', 'arm-cannoli', 'arm-brownie', 'arm-laser', 'arm64-churro'):
                text = '#!/bin/sh\necho "ran echod-%s $*"\n' % key + daemon + '\n'
                put('www/echod-' + key, text)
                sums += '%s  echod-%s\n' % (hashlib.sha256(text.encode()).hexdigest() if not damaged else '0' * 64, key)
            put('www/SHA256SUMS', sums)
            put('bin/wget', '#!/bin/sh\nexec cp "${3#file://}" "$2"\n', True)
            put('bin/id', '#!/bin/sh\necho 0\n', True)
            put('bin/uname', '#!/bin/sh\necho %s\n' % kernel, True)
            with open(SCRIPT) as f:
                script = f.read().replace('/etc/', d + '/etc/').replace('/run/justai-install', d + '/run/justai-install')
            r = subprocess.run(['sh', '-s', '--', *args], input=script, text=True, capture_output=True,
                               env={'PATH': d + '/bin:' + os.environ['PATH'], 'JUSTAI_URL': 'file://' + d + '/www'})
            self.assertFalse(os.path.exists(d + '/run/justai-install'), 'left its files behind')
            return r

    def test_each_echo_gets_its_own(self):
        board = 'T5_PRODUCT="x"\nT5_BOARD=%s\n'
        for release, conf, want in (
                (SHOW, '', 'arm'),
                (SHOW, board % 'athena', 'arm'),
                (SHOW, board % 'cronos618' + 'T5_ROOTFS_KEY=arm-cronos618\n', 'arm'),
                (SHOW, 'DATA_DEV=/dev/mmcblk0p13\nT5_PRODUCT="Echo Spot Linux"\n', 'arm-spot'),
                (SHOW, board % 'rook618' + 'T5_ROOTFS_KEY=arm-rook618\n', 'arm-spot'),
                ('techo5-dot v1.0.114 (f6a1db1)', '', 'arm-dot'),
                ('techo5-donut v1.0.114 (f6a1db1)', '', 'arm-donut'),
                ('techo5-cannoli v1.0.114 (f6a1db1)', '', 'arm-cannoli'),
                ('techo5-brownie v1.0.114 (f6a1db1)', '', 'arm-brownie'),
                ('techo5-laser v1.0.114 (f6a1db1)', '', 'arm-laser'),
                ('techo5-churro v1.0.114 (f6a1db1)', '', 'arm64-churro')):
            r = self.install(release, conf)
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertIn('ran echod-%s tools update --yes' % want, r.stdout)

    def test_one_that_has_justai_says_so_itself(self):
        r = self.install('techo5 rootfs v1.0.0 built', 'T5_BOARD=athena\n', 'KEY=arm-athena\nVERSION=v1.0.0\n', args=('--check',))
        self.assertIn('ran echod-arm tools update --check', r.stdout)

    def test_nothing_else(self):
        for release, conf, kernel in (('', '', '4.9'), (SHOW, 'T5_BOARD=skylight\nT5_PRODUCT="Skylight"\n', '6.1'),
                                      ('something else', '', '4.9'), ('techo5-brownie v1.0.114 (x)', '', '6.18.56')):
            r = self.install(release, conf, kernel=kernel)
            self.assertNotEqual(r.returncode, 0)
            self.assertNotIn('ran', r.stdout)

    def test_a_failure_is_told_without_the_log(self):
        r = self.install(SHOW, daemon='echo "2026/12/24 INFO noise" >&2; echo "Error: no room" >&2; exit 1')
        self.assertNotEqual(r.returncode, 0)
        self.assertIn('no room', r.stderr)
        self.assertNotIn('noise', r.stderr)

    def test_a_damaged_download_is_not_run(self):
        r = self.install(SHOW, damaged=True)
        self.assertNotEqual(r.returncode, 0)
        self.assertNotIn('ran', r.stdout)


if __name__ == '__main__':
    unittest.main()
