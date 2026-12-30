# Status and to-dos

Updated 2026-12-30. Covers this repository and `../selenote-server`. Keep it current: remove what is done, add what is found.

## Now

- Both apps work and are committed. They are on GitHub in `ultrafastwork`, as `selenote-desktop` and `selenote-server`. The server is not deployed, and the user has made a vault in the installed copy on their laptop: never open or change it.
- Done: vault and encryption, sync between devices, a Notesnook-like interface in light and dark, a sidebar with tabs, shortcuts and a narrow form, tags, notebooks with descriptions and a header, colors, favorites, pins, trash, attachments, version history, import of a Notesnook export, an export that can be imported again, replacing the recovery key, a settings dialog, automatic encrypted backups and restoring them, signed updates, finding and replacing in a note, selecting several notes, duplicating, links between notes, an archive, read-only notes, and an editor with a grouped toolbar, code blocks in color, tables, foldable sections, links, pasted pictures and Markdown while typing. NSGo is at 0.8.0.
- All tests passed on 2026-12-29, windowless and in real windows, with the export, the new recovery key, the notebook header and the settings. Four settings tests run windowless only; what they pretend was tried by hand in a trial copy: the tray icon, minimizing and closing to it and coming back, hiding from screenshots, and keeping the choices over a restart. `TestAttachments` and `TestPaste` skip parts in real windows. Most of the interface was also tried by hand that day, before the sidebar was rebuilt. The backups came after that: their tests passed in real windows, with the sidebar and settings tests, and backing up, a missing drive and both ways to restore were tried by hand in a trial copy. What is left: [pending-checks.md](pending-checks.md).
- Renamed from Sealnote on 2026-12-29, with the labels inside the encryption: nobody had notes yet, and vaults made before do not open. The installed Sealnote and its empty vault were removed. Version 0.1.0 was published on 2026-12-29, from `d88ddd6`; its files were downloaded and checked without signing in. Whether the user has installed it is not known. The desktop repository is public, the server's is private.
- Version 0.1.1 was published on 2026-12-29, from `d50d473`: finding and replacing, selecting several notes, duplicating. Its files were downloaded without signing in and are the ones built. It was tested headless, not yet in real windows. A vault made by 0.1.0's code opened whole in 0.1.1's. The update itself, from an installed 0.1.0, has not been tried.
- Version 0.2.0 was published on 2026-12-29, from `04284a6`. Its files were downloaded without signing in and are the ones built. It was installed that day on the user's laptop, where no version and no vault was before. A vault made by 0.1.1's code opened whole in it. New in it: links between notes, an archive, read-only notes, moving notebooks, a default notebook, a table of contents, a quick search. Checked by hand in a trial copy afterwards.
- Version 0.2.1 was published on 2026-12-29, from `96c1aeb`. It fixes what the checks by hand found, above all that Delete with several notes selected changed the open note's text. Its files were downloaded without signing in and are the ones built. The installed 0.2.0 updated itself to it, the first real use of the updater.
- Version 0.3.0 was published on 2026-12-29, from `4162263`. Its files were downloaded without signing in and are the ones built. New in it: text colors, fonts and sizes; formulas; cards for web pages and videos. All tests passed in real windows and it was tried by hand in a trial copy. Its release notes say to update all synced devices, as older versions refuse notes with these. The installed 0.2.1 updated itself to it, and the settings flickered during the download: they were built anew at each step of it.
- Version 0.3.1 was published on 2026-12-29, from `f61de21`. Its files were downloaded without signing in and are the ones built. It fixes that flicker, which was tested only without windows. The download of 0.3.1 itself still flickers, as 0.3.0 does it.
- Version 0.4.0 was published on 2026-12-29, from `acdea3e`. Its files were downloaded without signing in and are the ones built. New in it: renaming and deleting tags in the sidebar, the user's own colors, and a list of all attachments. All checks without windows passed on 2026-12-29, and it was not tried in real windows. A vault made by its code was edited with the code of 0.1.1 to 0.3.1 and lost nothing. The installed 0.3.1 updated itself to it, and the user saw no flicker: that is fixed.
- Version 0.5.0 is prepared and not published: checking for updates outside the settings, what's new after an update, exporting one note, printing. Ask the user first. It was tried by hand in a trial copy on 2026-12-30: [pending-checks.md](pending-checks.md).

## Next

The user's plan has six stages, one at a time; the first, organizing, is built with 0.4.0, and the second, sharing without a server, with 0.5.0. Then: 3. Spell check on the device only, a choice of toolbar buttons, image compression (ask first whether the original is kept), zoom, more themes, other languages from Indonesian on. 4. Reminders (explain first what happens while locked or closed; no note text in a notification unless chosen) and notes that expire (ask first: trash or deleted). 5. A password for chosen notes, two-step login, security keys: only a proposal in `encryption.md` until the user agrees. 6. Publishing as a web page, phone and web apps, a clipper: ask first, and suggest one to start with.
The user decides the order. The first two wait for the user.

1. Try a real Notesnook export. The user wants to do it later and has to make it: see [development.md](development.md).
2. Deploy the server, once the user names a machine and a domain: `../selenote-server/.agents/docs/deployment.md`. It builds for Linux.
3. Publish the next version when the user says yes. The installed app is updated only by its own updater: do not run a setup over it.

## Later

- The rest of [features.md](features.md).
- Look at the real Notesnook only when the user offers it. Never open notes, the vault, the profile, authentication or the inbox there, and keep no pictures.
- Known gaps in [development.md](development.md).
