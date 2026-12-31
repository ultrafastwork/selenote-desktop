# Pending checks

Checks that open real windows and take the keyboard. **Ask before running them:** someone may be using the computer. Remove an entry once it has passed.

To try the app by hand without touching a real vault, build it under another id, which gives it a data folder of its own:

```powershell
nsgo build -target windows_x64 -installers=false -name 'Selenote Trial' -id io.github.ultrafastwork.selenote.trial -output <folder>
```

An agent's desktop tools cannot drag from Explorer or press tray icons and notifications without access to File Explorer, and leave notifications out of their screenshots. With full control of the screen they could type sample passwords into a trial copy, through the clipboard. A trial copy built from a copy of the repository whose `main.go` opens a sample vault by itself, as the tests do, saves the first of them. The rest needs the user.

## Not seen in a real window yet

What was new in 0.1.1 and 0.2.0 passed by hand on 2026-12-29, with importing by the system's dialog, a snip from Win+Shift+S, WebP files, and locking while hidden in the tray.

What was new in 0.3.0 passed by hand that day too, in dark and light, at 100% display scaling. `TestCard` presses a card in a real window and sees one address opened, but answers for the browser itself.

What was new in 0.4.0 and 0.5.0 passed by hand on 2026-12-30, in dark, in a trial copy: what's new after an update, and only once; printing, with a PDF saved by the system's dialog; locking while the print window is open; exporting a note as a web page, and "Show in folder"; combining two tags; making a color with the picker; the list of attachments. The web view's folder (`%TEMP%\nsgo\WebView2`) held no word of the printed note, neither while it showed nor afterwards.

Not tried there: a press on the arrow button at the foot of the sidebar, a sheet from a real printer, exporting a note as Markdown or a Selenote file, renaming a tag to a new name, deleting a tag or a color to the end, and saving a copy from the list of attachments. After that try the print dialog was changed to open the print window by itself: that was seen to work, but nothing was printed from it again. All but the printer pass without windows.

What was new since 0.6.0 was tried by hand on 2026-12-31, in dark, in two trial copies with a local server, one in English and one in Indonesian. Passed: the right-click menu with suggestions, adding a word and the languages to check; themes, text size, toolbar buttons and changing the language; reminders, the calendar, typing a time, and missed reminders after a start; locking a note, a second lock, wrong passwords, and closing by the button, by Ctrl+Shift+K and by itself after five minutes; the server put back to a backup, with the question and signing in on both copies; the list of devices, signing one out, deleting the account, and what the other copy says then. It found menus that let the desktop shine through and a shortcut used twice, both fixed in 0.11.1.

Not tried there:

- 0.6.0: a smaller picture, and the tray menu after changing the language.
- 0.7.0: pressing a notification, also with the window hidden in the tray; one with a title that goes away with the lock; notifications turned off in Windows; a reminder while the computer sleeps. The user saw a notification come, and Windows had it in its list with the right words.
- 0.8.0 and 0.9.0: closing after the computer slept, moving a note to another lock, renaming a lock, and one recovery key for both.
- 0.10.0: signing in with an older password after one was changed.

A screenshot by an agent's desktop tools leaves out the web view until `msedgewebview2.exe` is allowed too: the page to print then looks empty.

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
