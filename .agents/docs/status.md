# Status and to-dos

Updated 2026-12-29. Covers this repository and `../sealnote-server`. Keep it current: remove what is done, add what is found.

## Now

- Both apps work and are committed. Neither repository has a remote, nothing is deployed, and nobody uses Sealnote for real notes yet.
- Done: vault and encryption, sync between devices, a Notesnook-like interface in light and dark, a sidebar with tabs, shortcuts and a narrow form, tags, notebooks with descriptions and a header, colors, favorites, pins, trash, attachments, version history, import of a Notesnook export, an export that can be imported again, replacing the recovery key, and an editor with a grouped toolbar, code blocks in color, tables, foldable sections, links, pasted pictures and Markdown while typing. NSGo is at 0.8.0.
- All tests passed on 2026-12-29, windowless and in real windows, with the export, the new recovery key and the notebook header. `TestAttachments` and `TestPaste` skip parts in real windows. Most of the interface was also tried by hand that day, before the sidebar was rebuilt. What is left: [pending-checks.md](pending-checks.md).
- `dist/` was built on 2026-12-29 from `55f20ce`. Nobody has run it or its installer yet.

## Next, in this order

1. Try the app and the installer in `dist/`. Ask first: see [pending-checks.md](pending-checks.md).
2. Try a real Notesnook export. The user has to make it: see [development.md](development.md).
3. Deploy the server, once the user names a machine and a domain: `../sealnote-server/.agents/docs/deployment.md`. It builds for Linux.

## Later

- A settings dialog. Notesnook's, seen on 2026-12-29 with the user's permission, is one large dialog: a search and grouped sections with icons at the left (account, customization, import and export, privacy and security, other), and at the right the chosen section, with green group titles and one row for each setting: name, a line about it, and its control at the right edge. Sealnote has these things spread over the main menu. What Notesnook sets there and Sealnote has no choice for:
  - Behaviour: the sidebar tab to start with, date and time formats, when the trash empties itself.
  - Editor: the title of a new note, font, text size, line height, Markdown while typing.
  - Backup: automatic encrypted backups, how often and where.
  - Privacy: hiding the window's contents from screenshots, how long until the vault locks (Sealnote: always 10 minutes).
  - Desktop: start with Windows, minimize or close to the tray.
- Look at the real Notesnook only when the user offers it. Never open notes, the vault, the profile, authentication or the inbox there, and keep no pictures.
- Known gaps in [development.md](development.md).
