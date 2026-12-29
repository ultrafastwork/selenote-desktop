# What Notesnook has and Selenote has not

Compared on 2026-12-29 from Notesnook's public source and this repository's code, not from the running app. It covers the main gaps, not every small option. Remove a line when it is built. The order within a group is a suggestion; the user decides.

Only learn from Notesnook's behavior. Its code, texts and assets are never copied: see the rules in `AGENTS.md`.

## First: once left out, now wanted

The user asked for these on 2026-12-29. The group before them is built. [development.md](development.md) says why they were left out: solve those problems, do not ignore them.

7. Formulas.
8. Web embeds. The user chose the design on 2026-12-29: a card with the title and address that opens in the browser. Selenote itself never contacts the site.

Older versions of Selenote do not know a new document type or attribute. What they do with one is in [development.md](development.md).

## Later, no order

- **Organizing:** renaming and deleting a tag in the sidebar, custom colors, a list of all attachments.
- **Reminders:** reminders with notifications, notes that expire.
- **Editor:** spell check, a choice of toolbar buttons, image compression.
- **Privacy:** a separate password for chosen notes (Selenote locks everything together), two-step login for sync, unlocking with a security key. These change the key design: write it in `encryption.md` and agree on it with the user first.
- **Sharing:** exporting a single note, printing or PDF, publishing a note as a web page. Publishing gives the server readable text, so it needs the user's decision first.
- **App:** phone and web apps, a web clipper, more themes, zoom, other languages, the first day of the week.
