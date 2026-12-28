# Status and to-dos

Updated 2026-12-29. Covers this repository and `../sealnote-server`. Keep it current: remove what is done, add what is found.

## Now

- Both apps work and are committed. Neither repository has a remote, nothing is deployed, and nobody uses Sealnote for real notes yet.
- Done: vault and encryption, sync between devices, a Notesnook-like interface in light and dark, a sidebar with tabs, shortcuts and a narrow form, tags, notebooks, colors, favorites, pins, trash, attachments, version history, import of a Notesnook export, and an editor with a grouped toolbar, code blocks in color, tables, foldable sections, links, pasted pictures and Markdown while typing. NSGo is at 0.8.0.
- All windowless tests passed on 2026-12-29. In real windows they passed that day before the sidebar was rebuilt, and most of the rest was tried by hand. What is left: [pending-checks.md](pending-checks.md).
- `dist/` holds a build of an older interface.

## Later

- Compare with the real Notesnook side by side. The user allowed it on 2026-12-29, but its privacy mode hides its window from screenshots. Do not work around that: only the user may switch it off.
- Try a real Notesnook export: see [development.md](development.md).
- The rest of the real-window checks, once the user says the laptop is free. Then build `dist/` again and try the app and its installer.
- Deploy the server: `../sealnote-server/.agents/docs/deployment.md`.
- Known gaps in [development.md](development.md). The ones that matter most before real use: showing or replacing the recovery key, and an export.
