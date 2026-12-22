#!/bin/sh
# Run as root on the phone (devel-su). Argument: private staging directory
# with sfalarmkeys and sfalarmkeys.service (default /tmp/sfak), owned by
# defaultuser or root and not writable by group or others. Files are copied
# into a root-only directory, checked, and installed from that copy.
set -e
S=${1:-/tmp/sfak}
owner_ok() { o=$(stat -c %U "$1"); [ "$o" = defaultuser ] || [ "$o" = root ]; }
no_gw() { [ $(( 0$(stat -c %a "$1") & 022 )) -eq 0 ]; }
if [ -L "$S" ] || [ ! -d "$S" ] || ! owner_ok "$S" || ! no_gw "$S"; then
  echo "refusing $S: not a private directory"; exit 1
fi
P=$(mktemp -d /root/sfak.XXXXXX)
trap 'rm -rf "$P"' EXIT
for f in sfalarmkeys sfalarmkeys.service; do
  cp -P "$S/$f" "$P/$f"
  if [ -L "$P/$f" ] || [ ! -f "$P/$f" ]; then echo "refusing $S/$f"; exit 1; fi
done
install -m 755 "$P/sfalarmkeys" /usr/local/bin/sfalarmkeys
install -m 644 "$P/sfalarmkeys.service" /etc/systemd/system/sfalarmkeys.service
rm -rf "$S"
systemctl daemon-reload
systemctl enable --now sfalarmkeys
sleep 2
systemctl is-active sfalarmkeys
journalctl -u sfalarmkeys --no-pager -n 5 | cut -c40-200
# Uninstall: systemctl disable --now sfalarmkeys;
#   rm /usr/local/bin/sfalarmkeys /etc/systemd/system/sfalarmkeys.service; systemctl daemon-reload
