# sfalarmkeys - stop alarms with the volume buttons

**Made for Jolla phones running Sailfish OS.** Tested on the Jolla Phone (2026) with Sailfish OS 5.2.

## What it does for you

On many phones you can silence a ringing alarm by pressing a volume button. Sailfish OS does not do that: the volume buttons just change the volume while the alarm keeps ringing.

With sfalarmkeys, pressing **either volume button** while an alarm or timer is ringing **dismisses it for the day**, exactly like tapping "Dismiss" on screen:

- A repeating alarm (for example every weekday) stays set and rings again next time.
- The power button keeps its normal snooze behaviour.
- When no alarm is ringing, the volume buttons work as usual. If a press briefly changes the volume while dismissing, the previous volume is put back.

## Install

You need a Jolla phone with Sailfish OS 5.x and **Developer mode** turned on (Settings > Developer tools) with a root password set. Then, in the Terminal app:

```sh
cd ~/Downloads
curl -LO https://github.com/Bigisoft/sfalarmkeys/releases/latest/download/sfalarmkeys-aarch64.tar.gz
tar xzf sfalarmkeys-aarch64.tar.gz && chmod 700 sfalarmkeys
devel-su sh sfalarmkeys/install.sh "$PWD/sfalarmkeys"
```

`devel-su` asks for your root password. That is all: the service starts right away and at every boot.

## How it works (technical)

- `timed` hands a ringing alarm to the alarm UI with `com.nokia.voland.open((uua{ss}a(a{ss})))` on the user's session bus and withdraws it with `close(u)`. sfalarmkeys watches those calls as a bus monitor and keeps the set of ringing alarm cookies.
- It reads the volume keys straight from evdev (`/dev/input/event*` devices that report `KEY_VOLUMEUP`/`KEY_VOLUMEDOWN`) **without grabbing them**, so the rest of the system still sees every key press.
- On a volume key press while an alarm rings, it answers `timed` the way the on-screen Dismiss does, `com.nokia.time.dialog_response(cookie, -2)` on the system bus (a `false` reply counts as a failure and the next press retries), then closes the alarm dialog with `com.nokia.voland.close(cookie)`.
  - Note: `com.jolla.alarm.ui.dismiss(cookie)` and `com.nokia.time.dismiss` only work on *snoozed* alarms; they silently do nothing for a ringing one.
- Because the keys are not grabbed, the home screen also handles the press as a volume change; the service reads the media volume (MainVolume2) and ringtone profile volume before, and restores them shortly after.
- Runs as root (bus monitoring and evdev need it). Written in Go, one static linux/arm64 binary, systemd unit `sfalarmkeys.service`.

### Requirements

Sailfish OS 5.x on aarch64 with the standard Clock app (`timed`, `jolla-alarm-ui`). Root (Developer mode).

### Build from source

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '-s -w' -o sfalarmkeys .
```

To install your build, put `sfalarmkeys`, `sfalarmkeys.service` and `install.sh` in one folder, `chmod 700` it, copy it to the phone and run `install.sh` on it as above.

## Uninstall

As root (`devel-su`):

```sh
systemctl disable --now sfalarmkeys
rm /usr/local/bin/sfalarmkeys /etc/systemd/system/sfalarmkeys.service
systemctl daemon-reload
```

## License

MIT, see [LICENSE](LICENSE). Not affiliated with Jolla.
