# Status and to-dos

Updated 2026-12-29. Covers this repository and `../sealnote-server`. Keep it current: remove what is done, add what is found.

## Now

- Both apps work and are committed. Neither repository has a remote, nothing is deployed, and nobody uses Sealnote for real notes yet.
- Done: vault and encryption, sync between devices, a Notesnook-like interface in light and dark, a sidebar with tabs, shortcuts and a narrow form, tags, notebooks with descriptions and a header, colors, favorites, pins, trash, attachments, version history, import of a Notesnook export, an export that can be imported again, replacing the recovery key, a settings dialog, automatic encrypted backups and restoring them, and an editor with a grouped toolbar, code blocks in color, tables, foldable sections, links, pasted pictures and Markdown while typing. NSGo is at 0.8.0.
- All tests passed on 2026-12-29, windowless and in real windows, with the export, the new recovery key, the notebook header and the settings. Four settings tests run windowless only; what they pretend was tried by hand in a trial copy: the tray icon, minimizing and closing to it and coming back, hiding from screenshots, and keeping the choices over a restart. `TestAttachments` and `TestPaste` skip parts in real windows. Most of the interface was also tried by hand that day, before the sidebar was rebuilt. The backups came after that: their tests passed in real windows, with the sidebar and settings tests, and backing up, a missing drive and both ways to restore were tried by hand in a trial copy. What is left: [pending-checks.md](pending-checks.md).
- `dist/` was built on 2026-12-29 from `9166195`, with the backups. That build has not been run. The build before it, from `732a803` and without backups, is installed on the user's laptop, for their user alone, and opened and quit cleanly. Since 07:16 that day it holds a vault, which no agent made on purpose: treat it as the user's, and do not open, lock or change it.

## Next, in this order

1. Try a real Notesnook export. The user has to make it: see [development.md](development.md).
2. Deploy the server, once the user names a machine and a domain: `../sealnote-server/.agents/docs/deployment.md`. It builds for Linux.

## Later

- What Notesnook's settings have besides: spell check, a list of toolbar buttons, image compression, the first day of the week.
- Look at the real Notesnook only when the user offers it. Never open notes, the vault, the profile, authentication or the inbox there, and keep no pictures.
- Known gaps in [development.md](development.md).
