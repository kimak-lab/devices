// Whether the window is on screen. It is not while the app runs in the tray.
export const page = $state({ visible: !document.hidden });

document.addEventListener('visibilitychange', () => (page.visible = !document.hidden));
