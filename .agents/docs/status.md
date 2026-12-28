# Status and to-dos

Updated 2026-12-29. Covers this repository and `../sealnote-server`. Keep it current: remove what is done, add what is found.

## Now

- Both apps work and are committed. Neither repository has a remote, nothing is deployed, and nobody uses Sealnote for real notes yet.
- Done: vault and encryption, sync between devices, a Notesnook-like interface in light and dark, tags, notebooks, colors, favorites, pins, trash, attachments, version history, import of a Notesnook export.
- All windowless tests passed on 2026-12-28. The current interface has never been seen in a real window: [pending-checks.md](pending-checks.md).
- `dist/` holds a build of an older interface.

## Next: the editor

Wanted by the user:

1. A more organized toolbar.
2. Inline code and code blocks, and other blocks worth having. Lexical's playground is the reference for ideas, not a list to complete.
3. Markdown shortcuts that turn into the result while typing.

What reading the code found (none of it tried in the app):

- Sealnote uses NSGo 0.7.0. **0.8.0 is out** and helps: `ui/richeditor.Toolbar` and `ToolbarButton`, `richeditor.Details` (collapsible sections), a bubble menu, block handles, and `OnPasteFiles` is now called, so pasting pictures can work.
- 0.8.0 also breaks us. `ui.Colored`, which we use 27 times, is gone. Read "Breaking" and "Migrating from 0.7" in its `CHANGELOG.md`. Upgrade in a commit of its own.
- `StarterKit` already has the commands and marks for headings 1 to 6, code, code blocks (with a `language`), underline, highlight, subscript, superscript, links, text alignment and horizontal rules. The toolbar shows only some. `TableKit` has commands for rows, columns, merging and headers.
- It already has typing rules too: `#` to `######`, `>`, `-` `+` `*`, `1.`, `[ ]`, three backticks with a language, `---`, `**bold**`, `*italic*`, `~~strike~~`, a code span, `==highlight==`, and typography such as `->`. No test of ours covers them.
- Likely gaps in those rules: `[text](url)`, `***bold italic***`, `1)`, tables, a mark that does not follow a space such as `(**bold**)`, languages outside a-z such as `c++`, and `[x]`, which seems to make an unchecked task.
- Rules are skipped in code blocks, and Backspace right after one brings back what was typed. Typography rules also change `!=` and `--`, and nothing seems to stop them in inline code: consider `NoTypography`.
- The editor draws a code block without syntax colors. NSGo has a highlighter for its other editors (`base/internal/syntax`, chroma), in an internal package; `Plugin.Decorations` could color text.

Documents are saved as JSON. A new node or mark must survive saving, syncing, version history and the Notesnook import, and an older Sealnote shows "This note cannot be shown" for a type it does not know.

## Later

- Compare with the real Notesnook side by side. The user will give access to run it and take screenshots. Wait for that.
- Try a real Notesnook export: see [development.md](development.md).
- The real-window checks, once the user says the laptop is free. Then build `dist/` again and try the app and its installer.
- Deploy the server: `../sealnote-server/.agents/docs/deployment.md`.
- Known gaps in [development.md](development.md). The ones that matter most before real use: showing or replacing the recovery key, and an export.
