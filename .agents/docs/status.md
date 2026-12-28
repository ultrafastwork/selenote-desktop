# Status and to-dos

Updated 2026-12-29. Covers this repository and `../sealnote-server`. Keep it current: remove what is done, add what is found.

## Now

- Both apps work and are committed. Neither repository has a remote, nothing is deployed, and nobody uses Sealnote for real notes yet.
- Done: vault and encryption, sync between devices, a Notesnook-like interface in light and dark, tags, notebooks, colors, favorites, pins, trash, attachments, version history, import of a Notesnook export, and an editor with a grouped toolbar, code blocks in color, tables, foldable sections, links and Markdown while typing. NSGo is at 0.8.0.
- All windowless tests passed on 2026-12-29. The current interface has never been seen in a real window: [pending-checks.md](pending-checks.md).
- `dist/` holds a build of an older interface.

## Later

- Paste pictures into a note: see the known gaps in [development.md](development.md).
- Compare with the real Notesnook side by side. The user will give access to run it and take screenshots. Wait for that.
- Try a real Notesnook export: see [development.md](development.md).
- The real-window checks, once the user says the laptop is free. Then build `dist/` again and try the app and its installer.
- Deploy the server: `../sealnote-server/.agents/docs/deployment.md`.
- Known gaps in [development.md](development.md). The ones that matter most before real use: showing or replacing the recovery key, and an export.
