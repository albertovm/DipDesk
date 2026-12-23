# Packs the program build-rpm.sh has already built. Not for building from source.
%global debug_package %{nil}
%global __os_install_post %{nil}
%global _build_id_links none

Name:           dipdesk
Version:        %{ddversion}
Release:        1
Summary:        Antenna analyzer for the NanoVNA
License:        GPL-3.0-or-later AND OFL-1.1
URL:            https://github.com/myqrplife/DipDesk
Recommends:     (chromium or chromium-browser or google-chrome-stable or microsoft-edge-stable or brave-browser)
Recommends:     xdg-utils
Recommends:     xdg-user-dirs

%description
DipDesk measures antennas, coax, chokes and filters with a NanoVNA connected
by USB. It shows SWR, impedance, Smith charts, cable length and loss, choke
blocking and filter response, and saves Touchstone files, CSV files and
one-page reports. It is in the style of the DipStick firmware, and works with
a NanoVNA running the stock NanoVNA-D firmware. A demo mode needs no NanoVNA.

%install
s=%{ddsrc}
install -Dm755 $s/dipdesk                         %{buildroot}%{_bindir}/dipdesk
install -Dm644 $s/linux/dipdesk.desktop           %{buildroot}%{_datadir}/applications/dipdesk.desktop
install -Dm644 $s/linux/60-dipdesk.rules          %{buildroot}%{_prefix}/lib/udev/rules.d/60-dipdesk.rules
install -Dm644 $s/linux/dipdesk.png               %{buildroot}%{_datadir}/icons/hicolor/256x256/apps/dipdesk.png
install -Dm644 $s/linux/dipdesk.svg               %{buildroot}%{_datadir}/icons/hicolor/scalable/apps/dipdesk.svg
install -Dm644 $s/linux/dipdesk.1                 %{buildroot}%{_mandir}/man1/dipdesk.1
install -Dm644 $s/README.md                       %{buildroot}%{_docdir}/%{name}/README.md
install -Dm644 $s/DipDesk-User-Guide.pdf          %{buildroot}%{_docdir}/%{name}/DipDesk-User-Guide.pdf
install -Dm644 $s/LICENSE                         %{buildroot}%{_licensedir}/%{name}/LICENSE
install -Dm644 $s/OFL.txt                         %{buildroot}%{_licensedir}/%{name}/OFL.txt

%post
# Pick up the USB rule, without needing a restart
if [ -d /run/udev ] && command -v udevadm >/dev/null; then
  udevadm control --reload || :
  udevadm trigger --subsystem-match=tty || :
fi

%postun
if [ -d /run/udev ] && command -v udevadm >/dev/null; then
  udevadm control --reload || :
fi

%files
%{_bindir}/dipdesk
%{_datadir}/applications/dipdesk.desktop
%{_prefix}/lib/udev/rules.d/60-dipdesk.rules
%{_datadir}/icons/hicolor/256x256/apps/dipdesk.png
%{_datadir}/icons/hicolor/scalable/apps/dipdesk.svg
%{_mandir}/man1/dipdesk.1*
%doc %{_docdir}/%{name}/README.md
%doc %{_docdir}/%{name}/DipDesk-User-Guide.pdf
%license %{_licensedir}/%{name}/LICENSE
%license %{_licensedir}/%{name}/OFL.txt
