<div align="center">

<img src="frontend/public/devices.png" alt="Device Manager icon" width="96">

# Device Manager

Manage Bluetooth, batteries, USB, and audio on your Linux laptop from one window.

[![Build](https://github.com/kimak-lab/devices/actions/workflows/build.yml/badge.svg)](https://github.com/kimak-lab/devices/actions/workflows/build.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

[Features](#features) · [Install](#install) · [Development](#development) · [Contributing](#contributing) · [License](#license)

</div>

Device Manager is a desktop app built with Go, [Wails v3](https://v3.wails.io), and Svelte. It talks to the services your distribution already runs (BlueZ, UPower, and PipeWire or PulseAudio), and it updates live as devices connect, disconnect, or change state.

## Features

**Bluetooth**
- Turn the adapter on or off, and scan for nearby devices
- Pair with PIN, passkey, or confirmation dialogs, then connect, disconnect, or remove
- Rename, trust, or block a device, and choose whether it may wake the laptop
- Inspect the device class, vendor and product IDs, profiles, and 7-day battery history

**Battery**
- Laptop battery level, status, time estimate, and health
- Battery levels of peripherals that report them

**USB**
- Live device list that follows plug and unplug events
- Vendor and product names, class, speed, driver, and interfaces

**Audio**
- Choose the default output and input
- Set volume, mute, and port per device
- Switch card profiles, such as A2DP (high quality) and HFP (with microphone)

## Platform support

Linux is the only supported platform. CI also builds Windows and macOS packages, but the features rely on Linux services, so those builds are not useful yet.

## Install

There is no published release yet, so build the app from source. You need:

- Go 1.26 or later
- Node.js and npm (CI uses Node.js 24)
- The GTK 4 and WebKitGTK 6.0 development packages (Ubuntu 24.04+, Debian 13+, or equivalent)

**1. Install the system packages**

```bash
# Debian / Ubuntu
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev \
  bluez upower pulseaudio-utils

# Fedora
sudo dnf install gcc pkgconf-pkg-config gtk4-devel webkitgtk6.0-devel \
  bluez upower pulseaudio-utils

# Arch Linux
sudo pacman -S --needed base-devel gtk4 webkitgtk-6.0 bluez upower libpulse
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
| Bluetooth | `bluetoothd` (BlueZ); battery history also needs `upower` |
| Battery | `upower` |
| USB | Nothing extra; `usb.ids` (from `usbutils` or `hwdata`) improves device names |
| Audio | `pactl` with JSON output (PulseAudio tools 16 or later), and PipeWire or PulseAudio |

## Development

```bash
wails3 dev      # run with hot reload
wails3 build    # production build in bin/devices
```

### How it works

Each tab has a Go service that reads a snapshot of the system and watches for changes. Bursts of changes are debounced, then the new state is sent to the frontend as a typed event.

| Service | Reads and controls | Watches |
|---------|--------------------|---------|
| `internal/bluetooth` | BlueZ over D-Bus | D-Bus signals |
| `internal/power` | UPower over D-Bus (read-only) | D-Bus signals, plus a 30-second poll |
| `internal/usb` | `/sys/bus/usb/devices` (read-only) | Kernel uevents over netlink |
| `internal/audio` | `pactl` | `pactl subscribe` |

### Project structure

```
main.go                 service and event registration, main window
internal/               one package per service, plus debounce
frontend/src/views/     one component per tab, plus the Bluetooth detail page
frontend/src/lib/       reactive store and shared components
frontend/bindings/      generated TypeScript bindings (do not edit)
build/                  build tasks and packaging for each platform
scripts/set-version.sh  writes the release version into package metadata
```

`wails3 dev` and `wails3 build` regenerate the bindings. To do it by hand, run `wails3 task common:generate:bindings`.

### Releasing

Pushing a tag such as `v1.2.3` makes CI build the packages (`.deb`, `.rpm`, Arch Linux, and AppImage for Linux) and publish them as a GitHub release with checksums. Tags with a suffix, such as `v1.2.3-rc.1`, become prereleases.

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

`npm run check` currently reports known errors about values that may be `null`, so CI does not block on it. Please don't add new ones; fixes are a good first contribution. The project has no automated tests yet, so those are welcome too.

## Acknowledgements

Built on [Wails](https://wails.io), [Svelte](https://svelte.dev), [godbus](https://github.com/godbus/dbus), [BlueZ](https://www.bluez.org), [UPower](https://upower.freedesktop.org), and [PipeWire](https://pipewire.org).

## License

Copyright 2026 Triadmoko Denny Fatrosa (<triadmoko12@gmail.com>)

Licensed under the [Apache License 2.0](LICENSE). You may use, modify, and distribute this project, including commercially, as long as you keep the license and copyright notices and state significant changes.
