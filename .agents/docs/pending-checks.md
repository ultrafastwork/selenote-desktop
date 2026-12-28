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
- The settings: the whole dialog, and what only Windows can show: the tray icon and its menu, minimizing and closing to it and coming back, starting with Windows, and being left out of a screenshot. `settings_test.go` checks these against a pretended Windows.
- Exporting, with the system's folder dialog, and `Show in folder`. `TestExportScreen` passes in a real window, but answers the folder dialog itself.
- The dialog that chooses an export to import. It opens the same way as "Attach files", which works.
- An import of a real Notesnook export.
- Ctrl+Alt shortcuts on keyboard layouts with AltGr.

## Built app and installer

Built on 2026-12-29 with the settings dialog. Neither the app there nor the setup program has been started. The setup program is not signed, so Windows may warn. Check first run, quitting and uninstalling.
