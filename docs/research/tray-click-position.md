# Tray left-click and icon position spike

This note covers Fyne `v2.8.3` and the pinned `fyne.io/systray` revision for the tray-popover work.

## Summary

Fyne's desktop tray API supports:

- assigning a native tray menu;
- assigning a splash/decorated window to the tray;
- opening that window from a tray left-tap;
- native right-tap or menu behavior.

It does **not** expose tray-icon screen coordinates. `fyne.io/systray` reports left and right tap callbacks, but it does not provide an icon rectangle or screen position.

For a custom popover, the safe implementation is:

1. use the tray left-tap callback to open a borderless Fyne window;
2. position it near the current pointer, clamped to the active monitor/work area;
3. retain the native menu as the right-tap fallback and add an explicit `Open` item;
4. do not assume exact icon coordinates, especially on Linux shells and Wayland.

## Fyne and systray behavior

The repository pins:

- Fyne: `v2.8.3`
- systray: `v1.12.3-0.20260810170012-af4e8e793ec4`

The relevant Fyne API is `desktop.App.SetSystemTrayWindow(fyne.Window)`. It wires left-tap tray behavior to show or toggle a window. Fyne also requires a tray menu for native menu behavior and may leave menu support platform-dependent.

Systray exposes `SetOnTapped(func())` and `SetOnSecondaryTapped(func())` for left and right tap callbacks. It also exposes `TrayOpenedCh` on Linux for menu-open events, but no icon-position API.

## Windows

### What works

- A left-tap callback is delivered by the tray window's `WM_LBUTTONUP` handling.
- A right-tap callback is delivered by `WM_RBUTTONUP`.
- The pointer position is available through `GetCursorPos`; the systray implementation already uses the cursor for native menu placement.
- The active monitor work area is available through `MonitorFromPoint` and `GetMonitorInfoW`, excluding the taskbar.
- Fyne can assign a splash window to the tray and left-tap can show or toggle it.

### Icon position

There is no tray-icon coordinate API. At click time, the pointer can be assumed to be over or beside the icon, but it is not an exact icon center or rectangle.

A popover can be anchored by:

- clamping a window beside the cursor to the active monitor work area;
- choosing the bottom edge first for a bottom taskbar;
- choosing top, left, or right when the taskbar occupies another edge;
- preserving a small margin.

### Recommended approach

Use `SetOnTapped` for the custom popover. Use the native cursor and active work area for placement. Keep `Open`, `Settings`, `Pause/Resume`, and `Quit` in a native right-click menu fallback.

## macOS

### What works

- Left-tap is handled on the status-item button.
- Right-tap is handled through the status-item right-click detector.
- AppKit can position an attached menu natively relative to the status item.
- Fyne's `SetSystemTrayWindow` can show a window on left-tap.

### Icon position

Systray exposes no `NSStatusItem` frame or icon coordinates. The status-item button's internal frame is available to native code, but this is behind a private implementation detail and is not exposed through Fyne or systray. The pointer position and menu-bar/Dock geometry can be used for a fallback.

### Recommended approach

Use Fyne/systray left-tap callbacks for opening the popover. Anchor using the pointer and the visible frame of the screen containing it, with preference for the top-right near the menu bar. Include a native `Open` menu item because macOS tray conventions can vary.

## Linux

### What works

- DBus StatusNotifier activates left and right/secondary activation differently depending on the desktop host.
- The host exposes a DBus menu, and menu opening/click events are handled separately.
- Tray left-click support is host-dependent. Some hosts send `Activate`, while others only open the menu or require an explicit menu item.
- `TrayOpenedCh` reports when the root DBus menu is opened.
- X11 applications can query the pointer and move a window, but Wayland generally does not allow independent positioning.

### Icon position

No portable tray-icon coordinate API exists in StatusNotifierItem. A D-Bus client cannot reliably obtain the icon rectangle. On X11, pointer position is usable as a best-effort anchor. On Wayland, leave placement to the window manager or use the default corner.

### Recommended approach

Use left-tap callbacks where the desktop host sends them. Always add an explicit `Open` item to the native menu. On X11, anchor near the pointer within the work area and respect the panel edge when detectable. On Wayland, use a fixed taskbar-edge/corner fallback and do not promise exact icon alignment.

## Popover recommendation

The popover should use platform fallbacks as follows:

- **Windows:** pointer plus active monitor work area, with taskbar-edge awareness.
- **macOS:** pointer plus the containing screen's visible frame, primarily top-right/menu-bar aware.
- **Linux X11:** pointer plus best-effort panel-edge/work-area handling.
- **Linux Wayland or unknown host:** screen corner nearest the taskbar/panel, or the window-manager default position.

Do not block popover implementation on retrieving an exact tray-icon rectangle. The native `Open` item is required as the fallback and should remain in the menu on every platform.

## Implementation checklist

- Register `SetOnTapped` for custom left-tap behavior.
- Keep `SetSystemTrayMenu` with `Open`, `Settings`, `Pause/Resume`, and `Quit`.
- Create a borderless splash/popover window.
- Hide on focus loss and Escape.
- Position beside the pointer and clamp to the active work area.
- Avoid any API or interaction that requires tray-icon coordinates.
- Add integration/build coverage for Windows, macOS, and Linux where native APIs differ.

## References

- Fyne `desktop.App`: `SetSystemTrayWindow` documents left-tap support and right-tap menu behavior.
- Fyne tray implementation: routes left-tap to `systray.SetOnTapped`.
- systray: `SetOnTapped`, `SetOnSecondaryTapped`, and `TrayOpenedCh`.
- Windows systray: `WM_LBUTTONUP`, `WM_RBUTTONUP`, `GetCursorPos`, and popup-menu positioning.
- macOS systray: status-item button left/right handlers and native `NSMenu` attachment.
- Linux systray: StatusNotifierItem `Activate`/`ContextMenu`/`SecondaryActivate` and dbusmenu events.
