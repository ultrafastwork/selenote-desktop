# Pending checks

Checks that open real windows and take the keyboard. **Ask before running them:** someone may be using the computer. Remove an entry once it has passed.

To try the app by hand without touching a real vault, build it under another id, which gives it a data folder of its own:

```powershell
nsgo build -target windows_x64 -installers=false -name 'Selenote Trial' -id io.github.ultrafastwork.selenote.trial -output <folder>
```

An agent's desktop tools cannot type into password fields, drag from Explorer, or press tray icons. For the first, build the trial copy from a copy of the repository whose `main.go` opens a sample vault by itself, as the tests do. The rest needs the user.

## Not seen in a real window yet

What was new in 0.1.1 and 0.2.0 passed by hand on 2026-12-29, with importing by the system's dialog, a snip from Win+Shift+S, WebP files, and locking while hidden in the tray.

What was new in 0.3.0 passed by hand that day too, in dark and light, at 100% display scaling. `TestCard` presses a card in a real window and sees one address opened, but answers for the browser itself.

Not seen in one yet, from 0.4.0, all of which passes without windows in dark and light: renaming, combining and deleting a tag from the sidebar's menu; making a color with the color picker, changing and deleting it; the list of attachments, with saving a copy from it by the system's dialog.

From 0.5.0, also passed without windows only:

- **Printing**, before 0.5.0 is published: the page shows in the dialog, "Print…" opens the system's window, a PDF saved there is whole, and locking meanwhile closes it all. Afterwards look for the note's words in the trial copy's data folder: the web view must have left none. The paper itself was checked by printing a sample to PDF with Edge, without a window.
- Exporting one note by the system's dialog, and "Show in folder".
- The Help menu, and the notice of an update in the sidebar.

These need the user:

- A press on a web card opens the real browser: an agent's desktop tools may not press web links.
- Formulas in a line at 150% display scaling.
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
