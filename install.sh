#!/bin/sh
# Puts JustAI on an Echo that runs TECHO5 (the Linux image), or brings one that has JustAI up to date.
#
# From a computer, over SSH:
#   ssh root@<address of the Echo> 'wget -qO- https://github.com/JustLABv1/justai-echo/releases/latest/download/install.sh | sh'
#
# It writes the system slot that is not running and restarts into it, on trial: if JustAI does not come up
# there, the Echo goes back to what it runs now. Settings, Wi-Fi and Home Assistant's key stay.
#   sh -s -- --check    only says what would be installed
set -eu
URL=${JUSTAI_URL:-https://github.com/JustLABv1/justai-echo/releases/latest/download}
say() { echo "justai: $*"; }
die() { echo "justai: $*" >&2; exit 1; }

mode=--yes
case "${1:-}" in
--check) mode=--check;;
"") ;;
*) die "unknown option $1 (there is only --check)";;
esac

[ "$(id -u)" = 0 ] || die "run this on the Echo as root"
[ -r /etc/techo5-release ] || die "this is not an Echo running TECHO5's Linux image; install TECHO5 first: https://github.com/HuskerMinion/techo5#readme"

# Which Echo this is. JustAI's own systems say it; TECHO5's by their release file and device.conf.
conf() { sed -n "s/^$1=//p" /etc/techo5/device.conf 2>/dev/null | tail -n 1 | tr -d '"'; }
key=$(sed -n 's/^KEY=//p' /etc/justai-release 2>/dev/null || true)
if [ -z "$key" ]; then
	release=$(head -n 1 /etc/techo5-release)
	case "$release" in
	"techo5-dot "*) key=arm-dot;;
	"techo5-donut "*) key=arm-donut;;
	"techo5-cannoli "*) key=arm-cannoli;;
	"techo5-brownie "*) key=arm-brownie;;
	"techo5-laser "*) key=arm-laser;;
	"techo5-churro "*) key=arm64-churro;;
	"techo5 rootfs "*)
		key=$(conf T5_ROOTFS_KEY)
		board=$(conf T5_BOARD)
		if [ -z "$key" ]; then
			case "$board:$(conf T5_PRODUCT)" in
			athena:*) key=arm-athena;;
			":Echo Spot Linux") key=arm-spot;;
			:) key=arm;;
			esac
		fi;;
	esac
fi
case "$key" in
arm|arm-athena|arm-cronos618) daemon=echod-arm;;
arm-spot|arm-rook618) daemon=echod-arm-spot;;
arm-dot|arm-donut|arm-cannoli|arm-brownie|arm-laser|arm64-churro) daemon=echod-$key;;
*) die "there is no JustAI for this device yet (${release:-$key})";;
esac
# The Echo Dot 4th gen on TECHO5's Linux 6.18 keeps its system as images, which JustAI has no release for.
if [ "$key" = arm-brownie ]; then
	case "$(uname -r)" in 6.*) die "there is no JustAI yet for the Echo Dot 4th gen on Linux 6.18, only on 4.9";; esac
fi
say "this Echo: $key"

# The new daemon runs from memory for the install only. It checks the release's signature itself.
dir=/run/justai-install
rm -rf "$dir"; mkdir -p "$dir"
trap 'rm -rf "$dir"' EXIT
say "fetching $daemon"
wget -qO "$dir/SHA256SUMS" "$URL/SHA256SUMS" || die "no answer from GitHub; is the Echo online?"
wget -qO "$dir/$daemon" "$URL/$daemon" || die "the download failed; is there room in memory? (df -h /run)"
(cd "$dir" && grep " $daemon\$" SHA256SUMS | sha256sum -c - >/dev/null) || die "the download is damaged; run this again"
chmod 755 "$dir/$daemon"
if [ "$mode" = --yes ]; then
	say "installing; the Echo restarts by itself. Leave it plugged in"
fi
# Its log lines start with the date and say nothing to whoever installs; an error does not.
"$dir/$daemon" tools update "$mode" 2>"$dir/log" || { grep -v '^20[0-9][0-9]/' "$dir/log" >&2; exit 1; }
