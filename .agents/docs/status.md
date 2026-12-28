# Status and to-dos

Updated 2026-12-29. Covers this repository and `../sealnote-server`. Keep it current: remove what is done, add what is found.

## Now

- Both apps work and are committed. Neither repository has a remote, nothing is deployed, and nobody uses Sealnote for real notes yet.
- Done: vault and encryption, sync between devices, a Notesnook-like interface in light and dark, a sidebar with tabs, shortcuts and a narrow form, tags, notebooks with descriptions and a header, colors, favorites, pins, trash, attachments, version history, import of a Notesnook export, an export that can be imported again, replacing the recovery key, a settings dialog, and an editor with a grouped toolbar, code blocks in color, tables, foldable sections, links, pasted pictures and Markdown while typing. NSGo is at 0.8.0.
- All tests passed on 2026-12-29, windowless and in real windows, with the export, the new recovery key, the notebook header and the settings. Four settings tests run windowless only; what they pretend was tried by hand in a trial copy: the tray icon, minimizing and closing to it and coming back, hiding from screenshots, and keeping the choices over a restart. `TestAttachments` and `TestPaste` skip parts in real windows. Most of the interface was also tried by hand that day, before the sidebar was rebuilt. What is left: [pending-checks.md](pending-checks.md).
- `dist/` was built on 2026-12-29 from `e40ad31`, with the app's icon (`assets/Icon.svg`). The installer of the build before it was run on the user's laptop that day, for their user alone, and the installed app opened and quit cleanly. It holds no vault yet: leave that to the user.

## Next, in this order

1. Have the user run the new installer over the installed copy, which still has the generic icon.
2. Try a real Notesnook export. The user has to make it: see [development.md](development.md).
3. Deploy the server, once the user names a machine and a domain: `../sealnote-server/.agents/docs/deployment.md`. It builds for Linux.

## Later

- Automatic encrypted backups: how often, how many and where, as a page of the settings. An export is not encrypted.
- What Notesnook's settings have besides: spell check, a list of toolbar buttons, image compression, the first day of the week.
- Look at the real Notesnook only when the user offers it. Never open notes, the vault, the profile, authentication or the inbox there, and keep no pictures.
- Known gaps in [development.md](development.md).
