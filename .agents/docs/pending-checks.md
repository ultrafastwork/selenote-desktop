# Pending checks

Checks that open real windows and take the keyboard. **Ask before running them:** someone may be using the computer. Remove an entry once it has passed.

To try the app by hand without touching a real vault, build it under another id, which gives it a data folder of its own:

```powershell
nsgo build -target windows_x64 -installers=false -name 'Selenote Trial' -id io.github.ultrafastwork.selenote.trial -output <folder>
```

An agent's desktop tools cannot type into password fields, drag from Explorer, or press tray icons. For the first, build the trial copy from a copy of the repository whose `main.go` opens a sample vault by itself, as the tests do. The rest needs the user.

## Not seen in a real window yet

What was new in 0.1.1 and 0.2.0 passed by hand on 2026-12-29, with importing by the system's dialog, a snip from Win+Shift+S, WebP files, and locking while hidden in the tray.

New in 0.3.0, tried only without windows and in the headless browser's pictures:

- Text colors, fonts and sizes: typing on after choosing one, and the menus in a narrow window.
- Formulas: how they stand in a line at 100% and 150% display scaling, a press on one, and typing `$x^2$`. The dialog, with Enter and Shift+Enter.
- A card for a web page: a press opens the browser once, and its edit button does not.

These need the user:

- "Copy image" in a real browser. Pictures were pasted from a clipboard filled by a script, and from the system's snipping tool.
- Files dropped from Explorer. Pasted files work.
- The right-click menu of the tray icon. Starting with Windows is registered as it should be, but nobody has signed in again to see it.
- Exporting, with the system's folder dialog, and `Show in folder`. `TestExportScreen` passes in a real window, but answers the folder dialog itself.
- Backups: a real USB drive (a drive letter made with `subst` was tried) and a folder in a synced drive. Restoring with the recovery key passes in `TestRestoreScreens` and was not tried by hand.
- An import of a real Notesnook export.
- Ctrl+Alt shortcuts on keyboard layouts with AltGr.
## Built app and installer

Installing, the first screen, quitting and installing over a copy that holds a vault passed on 2026-12-29: `vault.db` stayed the same byte for byte. Still to check: uninstalling, and a downloaded copy, which Windows may warn about because the setup program is not signed.

An agent inside the Claude desktop app must start the setup program from the user's Terminal panel. Started from the agent's own shell, it would install into a private copy of `AppData` and the registry.
