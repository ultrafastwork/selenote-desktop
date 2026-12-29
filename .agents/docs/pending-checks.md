# Pending checks

Checks that open real windows and take the keyboard. **Ask before running them:** someone may be using the computer. Remove an entry once it has passed.

To try the app by hand without touching a real vault, build it under another id, which gives it a data folder of its own:

```powershell
nsgo build -target windows_x64 -installers=false -name 'Selenote Trial' -id io.github.ultrafastwork.selenote.trial -output <folder>
```

## Not seen in a real window yet

- What is new in 0.1.1, all tested headless: the find bar (Ctrl+F and Ctrl+H from the text, the title and the list, the focus after Escape), selecting notes with Ctrl, Shift and Ctrl+A, and their menu.
- What came after 0.1.1, all tested headless: links between notes (typing `[[`, Ctrl+K, a press on a link, "Linked from"), the archive, read-only notes, moving a notebook by its menu, the default notebook, and the table of contents (scrolling, and dragging the window's edge while it is open), and the quick search (Ctrl+P from the text, the title and the list, where the keyboard is after Escape and after an action).
- The sidebar by hand: dragging the window's edge past the width where it becomes a strip. `TestSidebar` and `TestSidebarStrip` pass in real windows.
- The toolbar at the smallest window width, now 800, by hand. `TestToolbarOnOneLine` passes in real windows.
- Win+Shift+S and "Copy image" in a real browser. Pictures were pasted from a clipboard filled by a script.
- Files dropped from Explorer, and WebP pictures. Pasted files and JPEG work.
- The settings: the right-click menu of the tray icon, starting with Windows, and locking while hidden in the tray. `settings_test.go` checks these against a pretended Windows.
- Exporting, with the system's folder dialog, and `Show in folder`. `TestExportScreen` passes in a real window, but answers the folder dialog itself.
- Backups: a real USB drive (a drive letter made with `subst` was tried) and a folder in a synced drive. Restoring with the recovery key passes in `TestRestoreScreens` and was not tried by hand.
- One click on the note's delete button did nothing, a second after the settings closed. It worked the next time, also right after closing the settings. A key press in the font list was lost once in the same way.
- The dialog that chooses an export to import. It opens the same way as "Attach files", which works.
- An import of a real Notesnook export.
- Ctrl+Alt shortcuts on keyboard layouts with AltGr.

## Built app and installer

Installing, the first screen, quitting and installing over a copy that holds a vault passed on 2026-12-29: `vault.db` stayed the same byte for byte. Still to check: uninstalling, and a downloaded copy, which Windows may warn about because the setup program is not signed.

An agent inside the Claude desktop app must start the setup program from the user's Terminal panel. Started from the agent's own shell, it would install into a private copy of `AppData` and the registry.
