# What Notesnook has and Selenote has not

Compared on 2026-12-29 from Notesnook's public source and this repository's code, not from the running app. It covers the main gaps, not every small option. Remove a line when it is built. The order within a group is a suggestion; the user decides.

Only learn from Notesnook's behavior. Its code, texts and assets are never copied: see the rules in `AGENTS.md`.

## First

Chosen by the user on 2026-12-29, in this order.

1. Links between notes, and which notes link here.
2. Archive, and read-only notes. Archived notes of an import get the tag `archived` today.
3. Moving a notebook into another one, and a default notebook.
4. Table of contents of a note.
5. Command palette: a quick search for notes and actions.

## Second: once left out, now wanted

The user asked for these on 2026-12-29, after the first group. [development.md](development.md) says why they were left out: solve those problems, do not ignore them.

6. Text colors, fonts and sizes inside a note. They must stay readable in light and dark.
7. Formulas.
8. Web embeds. They load from the web, which can show that a note was read. Nothing may load by itself: agree on the design with the user first.

Older versions of Selenote do not know a new document type or attribute. Test first what one does with such a note: it may refuse to show it, or drop the attribute as it saves, which would lose content on a synced device. Never remove a type or attribute again.

## Later, no order

- **Organizing:** renaming and deleting a tag in the sidebar, custom colors, a list of all attachments.
- **Reminders:** reminders with notifications, notes that expire.
- **Editor:** spell check, a choice of toolbar buttons, image compression.
- **Privacy:** a separate password for chosen notes (Selenote locks everything together), two-step login for sync, unlocking with a security key. These change the key design: write it in `encryption.md` and agree on it with the user first.
- **Sharing:** exporting a single note, printing or PDF, publishing a note as a web page. Publishing gives the server readable text, so it needs the user's decision first.
- **App:** phone and web apps, a web clipper, more themes, zoom, other languages, the first day of the week.
