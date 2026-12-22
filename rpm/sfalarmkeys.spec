# Packs a prebuilt static aarch64 binary: no stripping, no debuginfo, no
# automatic dependency scan (the binary is static Go).
%global debug_package %{nil}
%global __os_install_post %{nil}
%global _build_id_links none
%define _binary_payload w6.xzdio
AutoReqProv: no

Name:       sfalarmkeys
Version:    %{?ver}%{!?ver:0.0.0}
Release:    1
Summary:    Stop ringing alarms with the volume buttons
License:    MIT
URL:        https://github.com/Bigisoft/sfalarmkeys
Requires:   systemd
Requires:   python3-base
Requires:   glib2
Requires:   dconf

%description
Pressing either volume button while an alarm or timer is ringing dismisses
it, exactly like tapping Dismiss on screen. A small root service watches the
alarm dialog and the volume keys. Made for Jolla phones.

%install
rm -rf %{buildroot}
install -D -m 755 %{_sourcedir}/sfalarmkeys %{buildroot}/usr/bin/sfalarmkeys
install -D -m 644 %{_sourcedir}/sfalarmkeys.service %{buildroot}/usr/lib/systemd/system/sfalarmkeys.service
install -D -m 755 %{_sourcedir}/sfupdate-check %{buildroot}/usr/libexec/%{name}/sfupdate-check
install -D -m 644 %{_sourcedir}/%{name}-update.service %{buildroot}/usr/lib/systemd/user/%{name}-update.service
install -D -m 644 %{_sourcedir}/%{name}-update.timer %{buildroot}/usr/lib/systemd/user/%{name}-update.timer
install -D -m 644 %{_sourcedir}/%{name}.repo %{buildroot}/usr/share/sfupdate/repos.d/%{name}

%pre
# first package install over an older script install: stop it and remove
# the copies no package owns
if [ "$1" -eq 1 ] && [ -e /etc/systemd/system/sfalarmkeys.service ]; then
    systemctl disable --now sfalarmkeys >/dev/null 2>&1 || :
    rm -f /etc/systemd/system/sfalarmkeys.service /usr/local/bin/sfalarmkeys
    systemctl daemon-reload >/dev/null 2>&1 || :
fi

%post
# daily update check: enabled for every user, started in the running session
# (it also takes away an update notice right after the update is installed)
systemctl --global enable %{name}-update.timer >/dev/null 2>&1 || :
if loginctl list-sessions 2>/dev/null | grep -q seat0; then
    systemctl-user daemon-reload >/dev/null 2>&1 || :
    systemctl-user start %{name}-update.timer >/dev/null 2>&1 || :
    systemctl-user start --no-block %{name}-update.service >/dev/null 2>&1 || :
fi
systemctl daemon-reload >/dev/null 2>&1 || :
# enabled through /etc (not a wants link in the package), so it can be
# switched off at boot like any service
if [ "$1" -eq 1 ]; then
    systemctl enable --now sfalarmkeys >/dev/null 2>&1 || :
fi

%preun
if [ "$1" -eq 0 ]; then
    if loginctl list-sessions 2>/dev/null | grep -q seat0; then
        systemctl-user stop %{name}-update.timer %{name}-update.service >/dev/null 2>&1 || :
    fi
    systemctl --global disable %{name}-update.timer >/dev/null 2>&1 || :
fi
if [ "$1" -eq 0 ]; then
    systemctl disable --now sfalarmkeys >/dev/null 2>&1 || :
fi

%postun
systemctl daemon-reload >/dev/null 2>&1 || :
if [ "$1" -ge 1 ]; then
    systemctl try-restart sfalarmkeys >/dev/null 2>&1 || :
fi

%files
%dir /usr/libexec/%{name}
/usr/libexec/%{name}/sfupdate-check
/usr/lib/systemd/user/%{name}-update.service
/usr/lib/systemd/user/%{name}-update.timer
%dir /usr/share/sfupdate
%dir /usr/share/sfupdate/repos.d
/usr/share/sfupdate/repos.d/%{name}
%defattr(-,root,root,-)
/usr/bin/sfalarmkeys
/usr/lib/systemd/system/sfalarmkeys.service
