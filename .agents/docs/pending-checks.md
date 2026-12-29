# Pending checks

Checks that open real windows and take the keyboard. **Ask before running them:** someone may be using the computer. Remove an entry once it has passed.

To try the app by hand without touching a real vault, build it under another id, which gives it a data folder of its own:

```powershell
nsgo build -target windows_x64 -installers=false -name 'Sealnote Trial' -id local.sealnote.trial -output <folder>
```

## Not seen in a real window yet

- The sidebar by hand: dragging the window's edge past the width where it becomes a strip. `TestSidebar` and `TestSidebarStrip` pass in real windows.
- The toolbar at the smallest window width, now 800, by hand. `TestToolbarOnOneLine` passes in real windows.
- Win+Shift+S and "Copy image" in a real browser. Pictures were pasted from a clipboard filled by a script.
- Files dropped from Explorer, and WebP pictures. Pasted files and JPEG work.
- The settings: the right-click menu of the tray icon, starting with Windows, and locking while hidden in the tray. `settings_test.go` checks these against a pretended Windows.
- Exporting, with the system's folder dialog, and `Show in folder`. `TestExportScreen` passes in a real window, but answers the folder dialog itself.
- Backups, all of it: `TestBackupSettings` and `TestRestoreScreens` have run windowless only. By hand: both system dialogs, a folder on a drive that is then unplugged, and a folder in a synced drive.
- The dialog that chooses an export to import. It opens the same way as "Attach files", which works.
- An import of a real Notesnook export.
- Ctrl+Alt shortcuts on keyboard layouts with AltGr.

## Built app and installer

Installing, the first screen and quitting passed on 2026-12-29. Still to check: uninstalling, installing over a copy that holds a vault (over one without a vault it works, and leaves the data folder alone), and a downloaded copy, which Windows may warn about because the setup program is not signed.

An agent inside the Claude desktop app must start the setup program from the user's Terminal panel. Started from the agent's own shell, it would install into a private copy of `AppData` and the registry.
