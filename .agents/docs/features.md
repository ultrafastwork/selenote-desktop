# What Notesnook has and Sealnote has not

Compared on 2026-12-29 from Notesnook's public source and this repository's code, not from the running app. It covers the main gaps, not every small option. Remove a line when it is built. The order within a group is a suggestion; the user decides.

Only learn from Notesnook's behavior. Its code, texts and assets are never copied: see the rules in `AGENTS.md`.

## First: everyday use

Recommended to the user, who has not chosen yet. None needs a server.

1. Find in a note, then replace.
2. Selecting several notes in the list, to move, tag, color, pin, trash or restore them together.
3. Duplicating a note.

## Then

4. Links between notes, and which notes link here.
5. Archive, and read-only notes. Archived notes of an import get the tag `archived` today.
6. Moving a notebook into another one, and a default notebook.
7. Table of contents of a note.
8. Command palette: a quick search for notes and actions.

## Later, no order

- **Organizing:** renaming and deleting a tag in the sidebar, custom colors, a list of all attachments.
- **Reminders:** reminders with notifications, notes that expire.
- **Editor:** spell check, a choice of toolbar buttons, image compression.
- **Privacy:** a separate password for chosen notes (Sealnote locks everything together), two-step login for sync, unlocking with a security key. These change the key design: write it in `encryption.md` and agree on it with the user first.
- **Sharing:** exporting a single note, printing or PDF, publishing a note as a web page. Publishing gives the server readable text, so it needs the user's decision first.
- **App:** phone and web apps, a web clipper, automatic updates, more themes, zoom, other languages, the first day of the week.

## Left out on purpose

Formulas, callouts, embeds, text colors, fonts and sizes inside a note: the reasons are in [development.md](development.md). Embeds also load from the web, which can show that a note was read. The user has seen this list and has not asked for them.