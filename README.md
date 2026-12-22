# sfalarmkeys - stop alarms with the volume buttons

**Made for Jolla phones running Sailfish OS.** Tested on the Jolla Phone (2026) with Sailfish OS 5.2.

## What it does for you

On many phones you can silence a ringing alarm by pressing a volume button. Sailfish OS does not do that: the volume buttons just change the volume while the alarm keeps ringing.

With sfalarmkeys, pressing **either volume button** while an alarm or timer is ringing **dismisses it for the day**, exactly like tapping "Dismiss" on screen:

- A repeating alarm (for example every weekday) stays set and rings again next time.
- The power button keeps its normal snooze behaviour.
- When no alarm is ringing, the volume buttons work as usual. If a press briefly changes the volume while dismissing, the previous volume is put back.

## Install

1. On your Jolla phone, allow apps from outside the Jolla Store: **Settings > Security > Untrusted software** and turn it on.
2. Download the latest **sfalarmkeys-...aarch64.rpm** from the [Releases page](https://github.com/Bigisoft/sfalarmkeys/releases/latest) on the phone.
3. Tap the downloaded file (in the browser's downloads or the File Manager) and confirm **Install**.

That is all: there is no app to open. The service starts right away and at every boot.

**Updating:** download the newer RPM from the Releases page and tap it.

## How it works (technical)

- `timed` hands a ringing alarm to the alarm UI with `com.nokia.voland.open((uua{ss}a(a{ss})))` on the user's session bus and withdraws it with `close(u)`. sfalarmkeys watches those calls as a bus monitor and keeps the set of ringing alarm cookies.
- It reads the volume keys straight from evdev (`/dev/input/event*` devices that report `KEY_VOLUMEUP`/`KEY_VOLUMEDOWN`) **without grabbing them**, so the rest of the system still sees every key press.
- On a volume key press while an alarm rings, it answers `timed` the way the on-screen Dismiss does, `com.nokia.time.dialog_response(cookie, -2)` on the system bus (a `false` reply counts as a failure and the next press retries), then closes the alarm dialog with `com.nokia.voland.close(cookie)`.
  - Note: `com.jolla.alarm.ui.dismiss(cookie)` and `com.nokia.time.dismiss` only work on *snoozed* alarms; they silently do nothing for a ringing one.
- Because the keys are not grabbed, the home screen also handles the press as a volume change; the service reads the media volume (MainVolume2) and ringtone profile volume before, and restores them shortly after.
- Runs as root (bus monitoring and evdev need it). Written in Go, one static linux/arm64 binary `/usr/bin/sfalarmkeys`, system unit `sfalarmkeys.service`.

### Requirements

Sailfish OS 5.x on aarch64 with the standard Clock app (`timed`, `jolla-alarm-ui`). Untrusted software allowed for the install; Developer mode is not needed.

### Packaging and building from source

sfalarmkeys is an RPM (`rpm/sfalarmkeys.spec`) built by GitHub Actions (`.github/workflows/rpm.yml`): a pushed version tag cross-compiles the service (`CGO_ENABLED=0 GOOS=linux GOARCH=arm64`) and runs `rpmbuild --target aarch64` on Ubuntu, then attaches the RPM to the release. The package installs `/usr/bin/sfalarmkeys` and `/usr/lib/systemd/system/sfalarmkeys.service` (enabled in `%post`, so it can be switched off like any service). Installing it over an older script install removes the old copies in `/usr/local/bin` and `/etc/systemd/system`.

To build locally on Linux, install `rpm` and Go, then follow the steps in the workflow file.

## Update notices

Once a day the phone asks GitHub whether a newer version of this add-on is out. If there is one, you get a notification; tap it to open the download page, then install the new RPM as before. Nothing is downloaded or installed on its own, and the notice goes away once the update is installed. Turn it off in a terminal on the phone with `dconf write /apps/sfupdate/enabled false` (this turns it off for all add-ons from the same author; `dconf reset /apps/sfupdate/enabled` turns it back on).

Technical: the user timer `sfalarmkeys-update.timer` (enabled for all users with `systemctl --global enable`, runs 10 minutes after the session starts and then hourly) runs `/usr/libexec/sfalarmkeys/sfupdate-check`. Each add-on registers itself in `/usr/share/sfupdate/repos.d/sfalarmkeys` and ships its own copy of the script; the first run of a day checks every registered add-on in one go (`https://api.github.com/repos/<repo>/releases/latest`, no account or token, so only public repositories), the others find it done (state and lock in `~/.cache/sfupdate`). A newer version is kept in dconf `/apps/sfupdate/available/<package>` for the apps and announced once per version with a notification whose tap action opens the release page in the browser. On every run, and right after an install, notices for versions now installed are withdrawn.

## Something went wrong?

Commands below go in the **Terminal** app (turn on **Settings > Developer tools** first); `devel-su` asks for the developer password you set there. Removing the add-on (see Uninstall) always puts the phone back the way it was.

- **The volume buttons do something unexpected around alarms**: stop the service with `devel-su systemctl stop sfalarmkeys` (the buttons only change the volume again), and `devel-su systemctl start sfalarmkeys` to turn it back on. To keep it off after restarts: `devel-su systemctl disable sfalarmkeys`.
- **An alarm still rings**: the alarm's own Snooze and Dismiss buttons always work.

## Uninstall

In the Terminal: `devel-su pkcon remove sfalarmkeys`. This stops the service and removes it; the volume buttons go back to only changing the volume.

## License

MIT, see [LICENSE](LICENSE). Not affiliated with Jolla.
