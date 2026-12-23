<div align="center">

<img src="frontend/public/devices.png" alt="Device Manager icon" width="96">

# Device Manager

Manage Bluetooth, Wi-Fi and Ethernet, batteries, USB, and audio on your Linux laptop from one window.

[![Build](https://github.com/kimak-lab/devices/actions/workflows/build.yml/badge.svg)](https://github.com/kimak-lab/devices/actions/workflows/build.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

[Features](#features) · [Install](#install) · [Development](#development) · [Contributing](#contributing) · [License](#license)

</div>

Device Manager is a desktop app built with Go, [Wails v3](https://v3.wails.io), and Svelte. It talks to the services your distribution already runs (BlueZ, NetworkManager, UPower, and PipeWire or PulseAudio), and it updates live as devices connect, disconnect, or change state.

## Features

**Home**
- See battery, network, sound, and every connected Bluetooth and USB device on one page
- Watch the current download and upload speed of each connected adapter
- See how busy the CPU, memory, and graphics card were during the last minute
- Get a warning when the battery of the laptop or a device is low

**Performance**
- Live charts of CPU, memory, and graphics card usage over the last minute
- Temperature, clock speed, swap, and video memory
- The processes that use the most CPU or memory

**Bluetooth**
- Turn the adapter on or off, and scan for nearby devices
- Pair with PIN, passkey, or confirmation dialogs, then connect, disconnect, or remove
- Rename, trust, or block a device, and choose whether it may wake the laptop
- Inspect the device class, vendor and product IDs, profiles, and 7-day battery history

**Network**
- Turn Wi-Fi on or off, scan, and connect, disconnect, or forget a network
- See Ethernet cable status, and connect or disconnect wired adapters
- Inspect each adapter's IP addresses, gateway, DNS, MAC address, link speed, and driver
- New WEP, Enterprise, and hidden networks must be set up in your system settings

**Battery**
- Laptop battery level, status, time estimate, and health
- Battery levels of peripherals that report them

**USB**
- Live device list that follows plug and unplug events
- Vendor and product names, class, speed, driver, and interfaces

**Audio**
- Choose the default output and input
- Set volume, mute, and port per device
- Set the volume of each app that plays sound, and choose its output
- Switch card profiles, such as A2DP (high quality) and HFP (with microphone)

**System tray**
- Connect paired Bluetooth devices and switch the audio output from the tray menu
- Get a notification when the battery of a mouse, headset, or other device is low
- Closing the window keeps the app in the tray; choose **Quit** in its menu to stop it

**Settings**
- Open the app at login
- Choose whether closing the window quits the app, and when a battery counts as low
- Use the app in English or Indonesian, and follow the language of the system or choose one
- Follow the system theme, or always use the light or dark one
- Check for updates, and choose whether they download automatically

## Platform support

Linux is the only supported platform. The features rely on Linux services, so Windows and macOS builds are on hold.

## Install

### Linux

```bash
curl -fsSL https://raw.githubusercontent.com/kimak-lab/devices/main/install.sh | sh
```

This installs the latest release into `~/.local` for your user only. It asks for administrator rights only if GTK 4 or WebKitGTK 6.0 is missing. You need Ubuntu 24.04+, Debian 13+, or an equivalent distribution, on x86-64 or ARM64.

To install a specific version, or to remove the app:

```bash
curl -fsSL https://raw.githubusercontent.com/kimak-lab/devices/main/install.sh | sh -s -- --version v1.2.3
curl -fsSL https://raw.githubusercontent.com/kimak-lab/devices/main/install.sh | sh -s -- --uninstall
```

If you prefer a package, download it from the [releases page](https://github.com/kimak-lab/devices/releases) and install it (use `arm64` instead of `amd64` on ARM64):

```bash
sudo apt install ./devices-linux-amd64.deb            # Debian / Ubuntu
sudo dnf install ./devices-linux-amd64.rpm            # Fedora
sudo pacman -U ./devices-linux-amd64.pkg.tar.zst      # Arch Linux
```

### macOS and Windows

Not supported yet. Bluetooth, network, battery, USB, and audio are all read from Linux services, so the app has nothing to show on these systems. See [Platform support](#platform-support).

### Updates

A copy installed with `install.sh` keeps itself up to date. It checks GitHub shortly after it starts and every 6 hours, downloads the new version in the background, verifies its signature, and installs it when you quit or choose **Restart now**. Closing the window to the tray installs it as well, and the tray menu also offers the restart.

To choose when to download, turn off **Automatic updates** in **Settings**. The app still checks and tells you about new versions, but it downloads one only when you choose **Download**. **Check now** looks for a new version right away.

If you installed a package (`.deb`, `.rpm`, or Arch Linux), the app only tells you when a new version is available. Builds from source never check for updates.

The installed version is shown at the bottom of the sidebar. In a terminal, run `devices --version`.

### Build from source

You need:

- Go 1.26 or later
- Node.js and npm (CI uses Node.js 24)
- The GTK 4 and WebKitGTK 6.0 development packages (Ubuntu 24.04+, Debian 13+, or equivalent)

**1. Install the system packages**

```bash
# Debian / Ubuntu
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev \
  bluez network-manager upower pulseaudio-utils

# Fedora
sudo dnf install gcc pkgconf-pkg-config gtk4-devel webkitgtk6.0-devel \
  bluez NetworkManager upower pulseaudio-utils

# Arch Linux
sudo pacman -S --needed base-devel gtk4 webkitgtk-6.0 bluez networkmanager upower libpulse
```

**2. Install the Wails CLI**

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

Make sure `$(go env GOPATH)/bin` is in your `PATH`. Run `wails3 doctor` to check your setup.

**3. Build and run**

```bash
git clone https://github.com/kimak-lab/devices.git
cd devices
wails3 build
./bin/devices
```

### Runtime dependencies

If one of these is missing, the rest of the app keeps working.

| Tab | Needs |
|-----|-------|
| Performance | Nothing extra for the CPU, memory, and AMD or Intel graphics; NVIDIA graphics need the NVIDIA driver with `nvidia-smi`. `pci.ids` (from `pciutils` or `hwdata`) provides the names of graphics cards |
| Bluetooth | `bluetoothd` (BlueZ); battery history also needs `upower` |
| Network | NetworkManager |
| Battery | `upower` |
| USB | Nothing extra; `usb.ids` (from `usbutils` or `hwdata`) improves device names |
| System tray | A desktop that shows tray icons; GNOME needs the AppIndicator extension, which Ubuntu includes. Without a tray, closing the window quits the app |
| Audio | `pactl` with JSON output (PulseAudio tools 16 or later), and PipeWire or PulseAudio |

## Development

```bash
wails3 dev      # run with hot reload
wails3 build    # production build in bin/devices
```

### How it works

Each tab has a Go service that reads a snapshot of the system and watches for changes. Bursts of changes are debounced, then the new state is sent to the frontend as a typed event. Performance is the exception: the frontend asks for new measurements while they are on screen, and nothing is measured otherwise.

| Service | Reads and controls | Watches |
|---------|--------------------|---------|
| `internal/performance` | `/proc` and `/sys`, and `nvidia-smi` for NVIDIA graphics (read-only) | Nothing; Home and Performance ask every second, and Performance asks for processes every 2 seconds |
| `internal/bluetooth` | BlueZ over D-Bus | D-Bus signals |
| `internal/network` | NetworkManager over D-Bus, and traffic counters in `/sys/class/net` | D-Bus signals; Home reads the counters every second while it is open |
| `internal/power` | UPower over D-Bus (read-only) | D-Bus signals, plus a 30-second poll |
| `internal/usb` | `/sys/bus/usb/devices` (read-only) | Kernel uevents over netlink |
| `internal/audio` | `pactl` | `pactl subscribe` |

### Project structure

```
main.go                 service and event registration, window options
desktop.go              window, tray, notifications, and single instance
handover.go             replaces the app with a copy without a window when it closes to the tray
internal/               one package per service, plus alerts, debounce, hwids, i18n, settings, tray, and update
frontend/src/views/     one component per tab, plus the Bluetooth detail page
frontend/src/lib/       reactive store and shared components
frontend/bindings/      generated TypeScript bindings (do not edit)
build/                  build tasks and packaging for each platform
install.sh              installs the latest release for the current user
scripts/set-version.sh  writes the release version into version.go and package metadata
scripts/release-notes.sh prints the section of a version in CHANGELOG.md
```

`wails3 dev` and `wails3 build` regenerate the bindings. To do it by hand, run `wails3 task common:generate:bindings`.

### Translations

English is written in the code. In the frontend, wrap text in `t('…')` and add its translation to `frontend/src/lib/locales/id.ts`; `npm run check` fails if it is missing. Messages of the Go services, the tray menu, and notifications are translated in `internal/i18n/id.json`, which a test compares with the source code.

### Releasing

Describe changes that users notice under **Unreleased** in [CHANGELOG.md](CHANGELOG.md). Before you tag a version, rename that heading to the version and date, such as `## 1.2.3 - 2026-12-31`, and add a new, empty `## Unreleased` above it. CI puts the section at the top of the release notes, and fails if a version has none. Prereleases without their own section use **Unreleased**.

Pushing a tag such as `v1.2.3` makes CI build the packages (`.deb`, `.rpm`, and Arch Linux) and publish them as a GitHub release with checksums. Tags with a suffix, such as `v1.2.3-rc.1`, become prereleases, which `install.sh` and automatic updates skip.

Both rely on the release files `devices-linux-<arch>.tar.gz`, `devices.png`, `SHA256SUMS`, and `SHA256SUMS.sig`, so keep those names.

#### Signing

Automatic updates only install a release that is signed by a key listed in `internal/update/release.pub`. CI signs releases with the `RELEASE_KEY` secret of the `release` environment, and fails if the key is not listed. To set it up:

```bash
openssl genpkey -algorithm ed25519 -out release.pem
openssl pkey -in release.pem -pubout >> internal/update/release.pub
gh secret set RELEASE_KEY --env release < release.pem
```

In the repository settings, limit the `release` environment to `v*` tags and require a reviewer. Keep an offline copy of `release.pem`, and never commit it: installed copies cannot update themselves to a release signed with an unknown key. To replace the key, first publish a release that lists both keys.

## Contributing

Bug reports, ideas, and pull requests are welcome.

- **Bugs:** [open an issue](https://github.com/kimak-lab/devices/issues) with your distribution, desktop environment, the affected device, and any terminal output. Remove Bluetooth addresses and serial numbers first.
- **Larger changes:** open an issue before you start, so we can agree on the approach.
- **Pull requests:** keep each one to a single change, and describe how you tested it and on what hardware.

Before you open a pull request, build the app once (`main.go` embeds the built frontend), then run:

```bash
go vet . ./internal/...
go test -race . ./internal/...
(cd frontend && npm run check)
```

CI runs the same checks on every pull request.

## Acknowledgements

Built on [Wails](https://wails.io), [Svelte](https://svelte.dev), [godbus](https://github.com/godbus/dbus), [BlueZ](https://www.bluez.org), [NetworkManager](https://networkmanager.dev), [UPower](https://upower.freedesktop.org), and [PipeWire](https://pipewire.org).

## License

Copyright 2026 Triadmoko Denny Fatrosa (<triadmoko12@gmail.com>)

Licensed under the [Apache License 2.0](LICENSE). You may use, modify, and distribute this project, including commercially, as long as you keep the license and copyright notices and state significant changes.
