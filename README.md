# Device Manager

Aplikasi desktop (Go + [Wails v3](https://v3.wails.io) + Svelte) untuk mengelola perangkat periferal di laptop Linux.

| Tab | Sumber data | Fitur |
|-----|-------------|-------|
| Bluetooth | BlueZ (D-Bus `org.bluez`) | Nyala/mati adapter, cari perangkat, pair (dengan dialog kode), hubungkan/putuskan, trusted, hapus pairing. Halaman detail per perangkat: ganti nama, blokir, Wake Allowed, kelas perangkat, ID vendor/produk, profil/UUID, baterai + riwayat 7 hari |
| Baterai | UPower (D-Bus) | Baterai laptop (persen, status, estimasi, kesehatan) dan baterai perangkat periferal |
| USB | sysfs `/sys/bus/usb/devices` + netlink uevent | Daftar perangkat live saat colok/cabut, kelas, kecepatan, driver, interface |
| Audio | PipeWire lewat `pactl` | Output/input utama, volume, mute, port, profil card (mis. A2DP ↔ HFP) |

Semua tab diperbarui otomatis: backend memantau sinyal D-Bus, uevent kernel, dan `pactl subscribe`, lalu mengirim event ke frontend.

## Kebutuhan

- Go 1.26+, Node.js + npm
- Wails CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Paket sistem: `libgtk-3-dev`, `libwebkit2gtk-4.1-dev` (cek dengan `wails3 doctor`)
- Runtime: `bluetoothd`, `upower`, `pactl` (paket `pulseaudio-utils`)

## Menjalankan

```bash
wails3 dev      # mode pengembangan dengan hot reload
wails3 build    # build produksi -> bin/devices
./bin/devices
```

## Struktur

```
main.go                     registrasi service & event, window utama
internal/bluetooth/         BlueZ: state, aksi, agent pairing (org.bluez.Agent1)
internal/power/             UPower: baterai
internal/usb/               sysfs + usb.ids + netlink uevent
internal/audio/             pactl: sink, source, card
internal/debounce/          penggabung rentetan event
frontend/src/App.svelte     layout & navigasi
frontend/src/views/         satu komponen per tab
frontend/src/lib/           store reaktif, ikon, dialog pairing
```

Binding TypeScript di `frontend/bindings` dibuat otomatis oleh `wails3 generate bindings` (juga dijalankan oleh `wails3 build`/`dev`).
