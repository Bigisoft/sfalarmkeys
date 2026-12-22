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

%description
Pressing either volume button while an alarm or timer is ringing dismisses
it, exactly like tapping Dismiss on screen. A small root service watches the
alarm dialog and the volume keys. Made for Jolla phones.

%install
rm -rf %{buildroot}
install -D -m 755 %{_sourcedir}/sfalarmkeys %{buildroot}/usr/bin/sfalarmkeys
install -D -m 644 %{_sourcedir}/sfalarmkeys.service %{buildroot}/usr/lib/systemd/system/sfalarmkeys.service

%pre
# first package install over an older script install: stop it and remove
# the copies no package owns
if [ "$1" -eq 1 ] && [ -e /etc/systemd/system/sfalarmkeys.service ]; then
    systemctl disable --now sfalarmkeys >/dev/null 2>&1 || :
    rm -f /etc/systemd/system/sfalarmkeys.service /usr/local/bin/sfalarmkeys
    systemctl daemon-reload >/dev/null 2>&1 || :
fi

%post
systemctl daemon-reload >/dev/null 2>&1 || :
# enabled through /etc (not a wants link in the package), so it can be
# switched off at boot like any service
if [ "$1" -eq 1 ]; then
    systemctl enable --now sfalarmkeys >/dev/null 2>&1 || :
fi

%preun
if [ "$1" -eq 0 ]; then
    systemctl disable --now sfalarmkeys >/dev/null 2>&1 || :
fi

%postun
systemctl daemon-reload >/dev/null 2>&1 || :
if [ "$1" -ge 1 ]; then
    systemctl try-restart sfalarmkeys >/dev/null 2>&1 || :
fi

%files
%defattr(-,root,root,-)
/usr/bin/sfalarmkeys
/usr/lib/systemd/system/sfalarmkeys.service
