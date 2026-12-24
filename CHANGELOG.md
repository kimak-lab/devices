# Changelog

What changed for users in each version of Device Manager. The section of a version becomes the text of its [GitHub release](https://github.com/kimak-lab/devices/releases), where you also find the versions before this file existed (0.2.0 and earlier).

## Unreleased

## 0.3.2 - 2026-12-24

### Fixed

- Opening the app no longer crashes the desktop portal, which other apps need for file dialogs, screenshots, and screen sharing. If the dock then shows a generic icon for the app, run the install command again.

## 0.3.1 - 2026-12-23

### Changed

- The app uses much less memory in the tray: closing the window now also stops the web view behind it. Opening the window from the tray takes a moment longer.
- Closing the window to the tray installs an update that is ready.
- Names of USB and graphics devices are looked up without loading the whole list into memory.

### Fixed

- The dock showed a generic icon instead of the icon of the app. If you installed the app with `install.sh`, run it again to get this fix.
- The list of processes in **Performance** was still measured while the window was hidden.

## 0.3.0 - 2026-12-23

### Added

- **System tray:** closing the window now keeps the app in the tray, if your desktop has one. From the tray menu you can connect paired Bluetooth devices, switch the audio output, and install a downloaded update. To quit when you close the window, as before, turn off **Keep running when closed** in **Settings**.
- **Notifications:** get one when the battery of a mouse, headset, or other device is low, or when an update is ready.
- **Volume per app:** the **Audio** tab lists the apps that play sound, and lets you set the volume, mute, and output of each.
- **Indonesian:** the app follows the language of your system, or the one you choose in **Settings**.

### Changed

- Opening the app a second time shows the window that is already open, instead of starting another copy.
- The app measures nothing while its window is hidden.

### Fixed

- Information on screen could stop updating while many changes came in, such as during a Bluetooth scan.
- The app could crash if you answered a pairing request just as it was canceled.

### Security

- Automatic updates only install releases with a valid signature. If the signature is not valid, the app still tells you about the new version, but does not install it.
