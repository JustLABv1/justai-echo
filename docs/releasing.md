# Making a release of JustAI for Echo

Start the **release** workflow on GitHub with a version such as `v1.2.0`, or push a tag of that name. It takes
about five minutes. Do not push to `main` meanwhile: GitHub then refuses to publish what was started before. Every Echo that installs updates by itself has it the next night.

What it does (`tools/justai/release.py`):

1. builds the daemon for each kind of Echo
2. fetches the systems TECHO5 published for them, named in `tools/justai/base.json`, and checks TECHO5's signature
3. puts JustAI's daemon in place of TECHO5's, and names the release in `/etc/techo5-release` and
   `/etc/justai-release`; nothing else in a system changes
4. writes `manifest.json` over all of them and signs it with JustAI's key

A version with a suffix (`v1.2.0-beta.1`) is published as a pre-release, which no device installs by itself.

## The signing key

Devices trust `releaseKey` in `echod/internal/update/trust.go`. The private half is the repository secret
`JUSTAI_RELEASE_KEY`, and a copy belongs somewhere safe outside GitHub. Whoever has it can put software on every
device. Lost, no device takes another update over the air: each has to be installed again by `install.sh` from a
release with a new key.

The manifest is believed for 400 days. Without a release for that long, make one.

## A newer TECHO5

1. Merge its changes: `git fetch upstream && git merge upstream/main`
2. Put its newest releases into `tools/justai/base.json`, with the names of their source archives
3. Try the release on an Echo, then publish it

The daemon and the system around it belong together, so do both at once.

## Trying a release before it is published

```sh
python3 tools/justai/release.py --version v1.2.0 --key release.key --out dist --only arm-athena
scp -O dist/justai-rootfs-arm-athena-v1.2.0.tar.gz root@$DEVICE:/data/techo5-linux/
ssh root@$DEVICE '/usr/local/sbin/slotctl install /data/techo5-linux/justai-rootfs-arm-athena-v1.2.0.tar.gz && reboot'
```
