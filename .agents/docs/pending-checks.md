# Pending checks

Checks that open real windows and take the keyboard. **Ask before running them:** someone may be using the computer. Remove an entry once it has passed.

To try the app by hand without touching a real vault, build it under another id, which gives it a data folder of its own:

```powershell
nsgo build -target windows_x64 -installers=false -name 'Sealnote Trial' -id local.sealnote.trial -output <folder>
```

## Not seen in a real window yet

- The rebuilt sidebar: tabs, folding, filters, the menus, and the strip while the window is resized. `TestSidebar` and `TestSidebarStrip` have run headless only.
- The toolbar at the smallest window width, now 800, by hand. `TestToolbarOnOneLine` passed in real windows down to 940.
- Win+Shift+S and "Copy image" in a real browser. Pictures were pasted from a clipboard filled by a script.
- Files dropped from Explorer, and WebP pictures. Pasted files and JPEG work.
- The dialog that chooses an export. It opens the same way as "Attach files", which works.
- An import of a real Notesnook export.
- Ctrl+Alt shortcuts on keyboard layouts with AltGr.

## Built app and installer

The files in `dist/` are older than the current interface. Build again first. The setup program has never been started. Check first run, quitting and uninstalling.
