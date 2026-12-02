# Changelog

## [0.1.1](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/compare/v0.1.0...v0.1.1) (2026-12-02)


### Features

* description URL extraction, conflict detection, snooze, daily agenda, autostart, auto-update ([6ae75c1](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/6ae75c1ea48f11487dd33b79e302616e58548b61))
* Epics 5+6 — Fyne tray app and settings window ([60882dd](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/60882dda1133376acdd8dc6a7f85ce0bf8f3a39a))
* flat-UI calendar icon, alerted tray state, OS-native toast wiring ([93e7494](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/93e7494dbdb86b4c868f7736fa8f8cc5b9c22e79))
* iCal auth ([#8](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/issues/8)) + comprehensive test suite (90%+ coverage) ([1740440](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/1740440954bd31eebf66a3c50e5e08063047d273))
* initial Go desktop app foundation (Epics 1-4, P0) ([0e618d1](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/0e618d1c6e9fe706a4d0c60fcc058f241ea0fbaf))
* package releases as .deb/.rpm, macOS .app, and Windows installer ([#3](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/issues/3) [#9](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/issues/9) [#11](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/issues/11)) ([0040e8e](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/0040e8e929cb98f35213bf8759701c336a47aff6))
* persist snooze, next-meeting header, quick-join click, fix goreleaser deprecation ([c3d53d9](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/c3d53d9fac5f907b804b57612e64fa6a0531b1eb))
* semver releases with GoReleaser and GHCR Docker publish ([f76a1a9](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/f76a1a9776c1392cd99bfa01183d6a8e3d7c07e8))
* **ui:** simplify settings with progressive disclosure and named calendar scopes ([980af86](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/980af8684ee440904e40f4cd36dad020f4cd7be4))
* **webhook:** add ntfy.sh format support ([f47a961](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/f47a961b9c91f0ec423e6b352d1dc367d569bbe0))


### Bug Fixes

* declare tray_mgr before notify_fn closure to resolve undefined reference ([41c5da8](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/41c5da8efdeceba80078ea928992be745eb788c6))
* replace undefined theme.EditIcon with theme.DocumentCreateIcon ([3618e91](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/3618e918237329435c4081001ac195981da36272))
* resolve cross-platform test failures and lint errors ([e525d06](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/e525d0608e4df1dc41729eb9f8e2108f5a308bc6))
* suppress errcheck lint on fmt.Sscanf and add mingw for Windows cross-build ([1baa993](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/1baa9935af33a3574a5bfb40cd9e9dc59729bbd0))
* suppress Windows console window and guard notification crash ([5be8a36](https://github.com/dirtybirthdaycake/youre-missing-a-meeting/commit/5be8a3672bb46921e328cfc8ffdb3885d39a0cc2))
