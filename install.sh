#!/bin/sh
# Installs Device Manager for the current user, without root:
#   curl -fsSL https://raw.githubusercontent.com/kimak-lab/devices/main/install.sh | sh
#
# Options (after "sh -s --"):
#   --version v1.2.3   install this version instead of the latest one
#   --uninstall        remove the app
#
# The installed app keeps itself up to date.
set -eu

REPO="https://github.com/kimak-lab/devices"
BIN_DIR="$HOME/.local/bin"
DATA_DIR="${XDG_DATA_HOME:-$HOME/.local/share}"
BIN="$BIN_DIR/devices"
ICON="$DATA_DIR/icons/hicolor/128x128/apps/devices.png"
DESKTOP="$DATA_DIR/applications/devices.desktop"
# Written by the app when "Launch at login" is on.
AUTOSTART="${XDG_CONFIG_HOME:-$HOME/.config}/autostart/devices.desktop"

say() { printf '%s\n' "$*"; }
die() {
  printf 'Error: %s\n' "$*" >&2
  exit 1
}
has() { command -v "$1" >/dev/null 2>&1; }

download() { # <url> <file>
  if has curl; then
    curl -fsSL --retry 3 -o "$2" "$1"
  else
    wget -qO "$2" "$1"
  fi
}

verify() { # <file>, in the current folder
  line=$(awk -v f="$1" '$2 == f' SHA256SUMS)
  [ -n "$line" ] || die "the release has no checksum for $1"
  printf '%s\n' "$line" | sha256sum -c - >/dev/null 2>&1 || die "the checksum of $1 does not match"
}

refresh_desktop() {
  if has update-desktop-database; then
    update-desktop-database "$DATA_DIR/applications" >/dev/null 2>&1 || true
  fi
  if has gtk-update-icon-cache; then
    gtk-update-icon-cache -qtf "$DATA_DIR/icons/hicolor" >/dev/null 2>&1 || true
  fi
}

missing_libs() { ldd "$1" 2>&1 | grep 'not found' || true; }

install_libs() {
  if has apt-get; then
    set -- sh -c 'apt-get update && apt-get install -y libgtk-4-1 libwebkitgtk-6.0-4'
  elif has dnf; then
    set -- dnf install -y gtk4 webkitgtk6.0
  elif has pacman; then
    set -- pacman -S --needed --noconfirm gtk4 webkitgtk-6.0
  else
    die "install GTK 4 and WebKitGTK 6.0 with your package manager, then run this again"
  fi
  say "Installing GTK 4 and WebKitGTK 6.0 (needs administrator rights)..."
  if [ "$(id -u)" -ne 0 ]; then
    has sudo || die "sudo is not available. Run this as root, then try again: $*"
    set -- sudo "$@"
  fi
  # Keep the package manager from reading the rest of a piped script.
  "$@" </dev/null || die "could not install GTK 4 and WebKitGTK 6.0"
}

uninstall() {
  rm -f "$BIN" "$ICON" "$DESKTOP" "$AUTOSTART"
  refresh_desktop
  say "Device Manager was removed."
}

main() {
  version=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --uninstall)
        uninstall
        return
        ;;
      --version)
        [ $# -ge 2 ] || die "--version needs a value, such as v1.2.3"
        version="v${2#v}"
        shift
        ;;
      *) die "unknown option: $1" ;;
    esac
    shift
  done

  [ "$(uname -s)" = Linux ] || die "only Linux is supported"
  if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_USER:-}" ]; then
    die "run this without sudo; it installs into your home folder"
  fi
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) die "unsupported processor: $(uname -m)" ;;
  esac
  has curl || has wget || die "curl or wget is required"
  for tool in tar gzip sha256sum awk ldd; do
    has "$tool" || die "$tool is required"
  done

  if [ -n "$version" ]; then
    url="$REPO/releases/download/$version"
  else
    url="$REPO/releases/latest/download"
  fi
  archive="devices-linux-$arch.tar.gz"

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' HUP INT TERM
  cd "$tmp"

  say "Downloading Device Manager ${version:-(latest version)}..."
  for file in SHA256SUMS "$archive" devices.png; do
    download "$url/$file" "$file" || die "could not download $url/$file"
  done
  verify "$archive"
  verify devices.png
  tar -xzf "$archive" devices

  if missing_libs ./devices | grep -q '\.so.* => not found'; then
    install_libs
  fi
  missing=$(missing_libs ./devices)
  [ -z "$missing" ] || die "this distribution is too old or not supported:
$missing"

  mkdir -p "$BIN_DIR" "$(dirname "$ICON")" "$(dirname "$DESKTOP")"
  # Renaming replaces the binary even while the app is running.
  cp devices "$BIN.new"
  chmod 755 "$BIN.new"
  mv -f "$BIN.new" "$BIN"
  cp devices.png "$ICON"
  cat >"$DESKTOP" <<EOF
[Desktop Entry]
Version=1.0
Type=Application
Name=Device Manager
Comment=Manage laptop peripherals
Exec="$BIN"
Icon=devices
Terminal=false
Categories=Utility;
StartupWMClass=io.github.kimak_lab.devices
EOF
  refresh_desktop

  say "Device Manager is installed. Open it from your app menu, or run: $BIN"
  say "It keeps itself up to date."
  other=$(command -v devices || true)
  if [ -n "$other" ] && [ "$other" != "$BIN" ]; then
    say "Note: another copy is installed at $other. Remove it to avoid running the old one."
  fi
}

# Last line on purpose: a partly downloaded script does nothing.
main "$@"
