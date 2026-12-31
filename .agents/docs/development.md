# Development notes

## Setup on Windows 11

1. Go 1.27.5 or later: `scoop install go`
2. NSGo's tool: `go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest`
3. `nsgo doctor` says what this machine can build. Windows needs nothing but Go.

To upgrade NSGo, read its release notes first, then run `go get github.com/nsgo-dev/nsgo@latest`, `go mod tidy` and both kinds of tests.

## Trying sync

Run `go run ./cmd/selenote-server` in `../selenote-server`, then turn on sync in the app with `http://127.0.0.1:8787`, any email, your vault password and your recovery key.

The vault is `vault.db` in the app's folder under `%APPDATA%`.

## NSGo findings (v0.8.0)

- `core.NewSignal` needs a comparable type. Slices take `core.NewSignalFunc(cx, v, nil)`.
- `ui` has no `Reason`: it is `base.Reason`.
- In real-window tests, a press while a dialog is still opening can miss its button. Advance the clock first.
- In tests, press `id:rich-editor-content` and type into `id:editor >> role:textbox`: the editor's inner parts ignore the view's test id.
- `-target web` runs in a headless browser, which SQLite cannot be built for. `internal/vault/preview_js.go` stands in for it, only there. The browser draws text and scroll bars a little differently from Windows.
- `ui.List` highlights whole rows. The group names are part of rows, so `noteRow` draws the selection itself.
- Pictures in a pasted page would load from the web by themselves. `notes.go` replaces their view.

- `richeditor.ParseHTML` drops images inside text and spaces that stand alone between two marks. `internal/notesnook` works around both.
- `Style.StyleFunc: ui.Colored(…)` is gone in 0.8.0: use color tokens such as `core.ColorTextMuted`, or `core.ThemeColor("name")` for a color `theme.go` adds.
- The bare `insertTable` command leaves the caret outside the table. `notedoc.InsertTable` does not.
- `OnPasteFiles` gives an empty name for a picture and no bytes, and the text pasted with it is dropped. Word and Excel copy a picture beside their text. So `paste.go` reads the clipboard itself: the text if there is any, else the picture. On Windows (read in 0.8.0's source) the picture stays in memory, with no temporary file.
- Typing over a selected picture replaces it, so `notedoc.InsertFiles` leaves the caret on the line after.
- A selection of everything (Ctrl+A) is an `AllSelection`, not a `TextSelection`.
- Open system dialogs from `s.window`, never `s.app`. The app's own scope belongs to a hidden window, which gets the keyboard as the dialog closes: what is typed next is lost. Tests answer the dialogs themselves and cannot show it.
- A menu, and a dialog opened from one, leaves the focus nowhere in a real window, though headless it can come back by itself. Give it back with `session.Focus` through `Post`.
- The rich editor swallows every Ctrl+letter, so menu shortcuts are dead in the text unless `editor.go` binds them with `FocusWithin`.
- `AutoFocus` acts only when an input first mounts. A view that is used again does not mount again.
- A `ui.Sidebar` row keeps the `Trailing` it was first given. Pass a node that follows a signal. The same goes for `Leading`, `Content` and `Menu`.
- Excel copies table rows without the table around them. `wholeTable` in `paste.go` adds it.
- `nsgotest`'s `Paste` and `DropFiles` skip the test in real windows, so `TestPaste` and `TestAttachments` run fully only headless.
- An attachment is an `image` node whose source is `selenote-image:<id>` or `selenote-file:<id>`. Copy and paste keep image nodes, and would lose a node type of our own.

## The editor

All of it is in `internal/notedoc`, tested without a window.

- NSGo's own typing rules are switched off (`kit[i].Rules = nil`). Compared in our editor on 0.8.0, most work, but these do not: `[text](url)`, `***both***`, a mark after `(`, `1)`, `- [ ]`, `[x]` as a checked task, `~~~`, languages such as `c++`, and three backticks followed by Enter. They also change `*` inside a code span being typed, `!=` and `--`, and Ctrl+Z takes the typed text away with the change.
- A rule of ours first puts in what was typed, then makes the change as an undo step of its own. So Ctrl+Z, or Backspace right after, brings back the typed text. Text composed with an input method is never changed.
- Nothing changes in a code block or code span, after a backslash, or inside a web address. `![text](url)` stays text, since showing it would load it from the web.
- The caption, language and copy button of a code block are drawn, not in the document. Colors are found again at each change, up to 40,000 characters.
- `toolbar.go` measures its room and moves buttons into "More formatting" by their `keep`. `TestToolbarOnOneLine` guards it.

Before anything new is kept in a note or the vault, try it with the code of older versions, from v0.2.0 to the latest:

1. Make a `git worktree` of each tag, all in one empty folder outside the repository, with a junction there named `selenote-server` that points to the real one. Without it the sync tests are skipped, not failed: look for PASS.
2. Put one test in each copy's `internal/vault` that makes the new thing by hand, as that code does not know it. Take it through saving, a sync, an edit on a second device, reopening and restoring a backup, and compare it and the notes after each step. Run the copies at the same time.
3. Delete the junction itself first, never what it points to, then the worktrees.

New things are best a new `Kind` of item beside the note, with what they say in fields that old code keeps, such as `Title` and `Pinned`: see `flags.go` and `dates.go`.

What a note can hold, and older versions:

- A note with a mark or node type that a version does not know is refused by it as a whole: "This note cannot be shown". It then never writes the document, so nothing is lost. Tried with the code of 0.1.1 and 0.2.0, on the marks and nodes added after 0.2.1: opening, tagging, copying and exporting such a note keep it as it was.
- An unknown attribute of a known type is dropped in silence, and the next save loses it. So new things are new types, never new attributes.
- An export that holds such notes says version 2 in its `data.json`. Older versions refuse it, where they would have imported those notes as plain text. `notedoc.Later` decides.

Text colors, fonts and sizes (`style.go` in `internal/notedoc`):

- Each choice is a mark of its own, such as `color-red`, as NSGo styles marks by their names and not by attributes.
- Unlike Notesnook's, the colors are a fixed set with a light and a dark form each. A test holds them to a contrast of 4.5 on the page and on a highlight. Sizes are steps relative to the size in the settings.
- NSGo's HTML writer and reader know none of this. `Wrap` puts the names into the text for the way through, for the export and the import.
- The import takes the nearest color and size. Black and white become no color: they were only the text of a light or dark page.

Formulas (`formula.go`, also in `internal/notedoc`):

- The node types `formula` (in the text) and `formulaBlock` (a line of its own) keep TeX in `tex`. As plain text they are `$tex$` and `$$tex$$`, which is what search finds.
- `github.com/nsgo-dev/nsgo-rich/formula`, by NSGo's makers, draws them in the app itself with a font it brings. It loads nothing from the web. It has no tagged versions, so `go.mod` names a commit. It is under the Apache License; `nsgo build` puts its notices into the app.
- The editor does not see the baseline of a canvas in a node view. So a formula in the text is drawn as an attachment of a `core.Text` of its own.
- A press in a node view with an `OnPress` does not select the node first. Use the node's position, not the selection.
- Typing `$x^2$` makes a formula, `$$x^2$$` alone in a paragraph one on its own line, and `$$` with Enter opens the dialog. Prices and shell variables such as `$5-$10` stay text.
- Unlike Notesnook, a dialog writes the formula, with a preview and the name of what was not understood.
- `WrapNode` takes them through HTML as `Wrap` does for looks. An exported page has them as MathML, which browsers draw. The import reads the TeX that Notesnook's HTML export keeps beside its drawing. In a Markdown export they stay text.

Cards for web pages and videos (`embed.go` in `internal/notedoc`, `card.go`):

- The node type `embed` keeps `href` and `title`. A press opens the browser, by way of `openLink`. Selenote never contacts the site, so it fetches no title or picture: the user writes the title.
- `WebAddress` takes only http and https, reads the code that sites give for embedding, and turns the player of a YouTube or Vimeo video into the page of the video, as players work only inside other pages. It is applied again on a press, since a note may come from elsewhere.
- The import makes cards of Notesnook's embeds. An exported page has a link.

Finding (`find.go`, and `find.go` in `internal/notedoc`):

- NSGo's `Search` finds and marks. What is found is drawn, not in the document. It opens a folded section by itself.
- NSGo reads `$` in a replacement as a group even with `Literal`. `Query.search` doubles it, or `5` would lose a dollar.
- `Replace all` is one undo step, and keeps the note as it was in the version history.
- The bar stays open from note to note. A lock forgets what was looked for.

Links between notes (`links.go`, and `links.go` in `internal/vault`):

- A link to a note is an ordinary link whose address is `selenote-note:<id>`, so there is no new document type. Tried with the code of 0.1.1: it keeps such links as it edits, saves and copies, and a press on one does nothing.
- One dialog (Ctrl+K, or typing `[[`) finds notes and takes addresses. Notesnook has two. `[[` after a letter or in code asks nothing.
- A followed link opens in a tab of its own, as there is no way back in a tab.
- A link keeps the text it was given when the other note is renamed. Resting the pointer on it shows the title of now.
- Which notes link here is searched for in the documents (`LinksTo`), not stored.
- An export and an import give notes other names and IDs, so both write the links anew. Notesnook's export is assumed to name a note by its path, which a real export has not shown yet.

The table of contents (`outline.go`, `internal/notedoc/outline.go`):

- It is read from the headings and never written into the note, so it needs no document type.
- Its button is in the bottom bar: the toolbar has no room for one more at the smallest window width.
- Beside the text it stays open for all notes, which the preferences keep. Where a note is narrower than `outlineBelow` it goes over the text and closes after a choice.
- The heading that stands out is the caret's while the caret shows, else the one at the top of the text.

The quick search (`quick.go`, Ctrl+P):

- One field finds notes, places and actions. A note is found by its title first, and by its text after everything else.
- `quickActions` is the list of what can be done. Add a new action of the app there too. It has nothing that deletes for good.
- What is typed or found is never kept. The trash is not searched.
- An action runs through `Post`, after the dialog has given the keyboard back, or the dialog would take it from what the action opens.

The archive and read-only notes (`flags.go`; how they are stored: [sync.md](sync.md)):

- An archived note shows only in the archive, not under its notebooks, tags, colors or favorites. It can still be edited, linked to and found from the link dialog.
- Read-only covers the title and the text. Tags, color, notebooks, pin, archive and trash can still change. A version cannot be restored into it.
- A copy and a conflict copy are neither archived nor read-only.

Reminders (`reminders.go`, `internal/vault/dates.go`; how they are stored: [sync.md](sync.md)):

- A note has one reminder, which can repeat. Every time is counted from the first one, so a reminder on the 31st comes on the last day of a shorter month and on the 31st again after it.
- Selenote itself waits for the time and shows a notification then. After a lock it keeps only the times and how they repeat, never which note or a word of it. Closed, or not unlocked since it started, it shows none: what was missed is listed after unlocking.
- Windows could show one while Selenote is closed (`Notification.At`), but then Windows keeps the time unencrypted. Left out until the user asks for it.
- A notification says only that there is a reminder. With `ReminderTitles` it has the title, but not while locked, and a lock takes those back that still show. Its ID says nothing of the note either.
- The clock is read at least once a minute, as a timer does not count while the computer sleeps. Use `s.clock()`, which a test can move, and not `time.Now()`.
- "Done" removes a reminder that comes once, and records the time in one that repeats.
- The calendar of NSGo writes months and weekdays in English when the app speaks Indonesian: NSGo has no Indonesian. `dateFormat` uses numbers there. Its popup lets a little of what is behind it through past the window's edge: `ui.DatePicker` has nothing to change its background, unlike the menus.

Notes that expire (`expire` in `reminders.go`):

- They go to the trash, never further. They count as trashed when Selenote put them there, not from the day they expired, or emptying the trash by itself could delete them at once.
- The open note waits. With an account, the first sync after unlocking comes first, as another device may have changed the day.
- The day is taken off once it has done its work, and also from a note that is brought back from the trash, a backup or an import after it. Otherwise the note would go again.
- Two devices can each put the same note in the trash. `sameContent` takes that for the same change, so it makes no conflict copy.

The default notebook gets the notes that are not started in a notebook, also those started in favorites, a tag or a color. It lives in the vault, not in the preferences, so all devices use the same one.

Left out on purpose at first. What is still wanted: [features.md](features.md).

- Highlight colors: one color, so an import keeps the highlight and not its color.
- Callouts and mentions: each needs a document type of its own.
- Web pages and videos that play inside the note: they load from the web, which can show that a note was read. The user chose cards instead.
- A bubble menu, a slash menu and dragging blocks: a second way to do what the toolbar and typing do.
- Tables by typing `|a|b|`.

## The sidebar

- Under 1040 points of window width it is a strip of icons, and opens over the list. In a wider window the user chooses.
- The sort order and that choice are in NSGo's storage, which is not encrypted. Shortcuts name notebooks and tags, so they are in the vault. The filters are cleared by a lock.

Renaming and deleting a tag (`tags.go`, `internal/vault/tags.go`):

- A tag is only a word in its notes, so both change every note that has it, also those in the archive and the trash, in one transaction. No text changes, so no note moves in the list or gets a version.
- Renaming to a tag that exists asks first, as the two cannot be told apart afterwards. A tag that only notes in the trash have counts too.
- A note edited on another device meanwhile becomes a conflict copy, as with any change of a tag.

The user's own colors (`colors.go`, `internal/vault/colors.go`; how they are stored: [sync.md](sync.md)):

- The sidebar shows a usual color only when a note has it, and an own one always, as it is changed and deleted there.
- A color close to white or black gets a ring, or it would vanish on one of the two pages.
- An export whose notes use one says version 3. Versions up to 0.3.1 refuse it, where they would have dropped the color.
- Notesnook's exports name a color and not its value, so the import still makes a tag of an unknown one.

`question` in `screens.go` asks before something is deleted or combined. Its words are found as it opens: read from signals, they would change while it closes.

## The list of attachments

`attached.go` shows what `vault.Attachments` finds in the notes: nothing about it is stored.

- An attachment has no name of its own. The last changed note that has it gives the name.
- It counts notes in the archive and the trash, as they keep their attachments too. What only an earlier version has is left out, so the vault can be larger than the total.
- While a dialog is open, `saveCopy` reports a problem in it, as the notice would be behind it.

## Selecting several notes

- A press in a `ui.List` does not take the keyboard from where it was. `notes.go` does, or Delete with notes selected would change the open note's text. This happened in 0.2.0.
- One selected note is the open one. Several leave the open note as it is.
- Only selected notes that the list shows count. A search or another section takes the others out of the selection (`prune`), so nothing happens to a note out of sight.
- `markAll` saves the notes one by one and stops at the first that fails. It only changes marks, never text, so the notes keep their place and get no version.
- A copy of a note shares its attachments, which stay as long as any note or version names them.
- A menu keeps the notes it was opened for (`held`).
- `tools/check.ps1` draws the pictures in eight parts and runs the app's tests in two. Each part of the pictures builds the app for the web: with nineteen of them at once the computer was so busy that a test failed that passes alone. In one run no two tests may draw a picture of the same name. On 2026-12-30 all of it took about two and a half minutes on a busy laptop; tests that did not change come from the cache.

## Settings

- `prefs` is one JSON text in NSGo's storage, which is not encrypted. It holds only choices from lists: a free text, such as a title of the user's own for new notes, would have to go in the vault.
- An open editor cannot follow a change of font or Markdown. `rewrite` saves the note and builds the editor again as the settings close.
- A dialog opened from the settings leads back to them (`backTo`).
- The main window is not `desktop.MainWindow` yet while its first view is built. `desktop.CurrentWindow` is.
- Emptying the trash by age deletes on all devices. A note restored elsewhere meanwhile survives, by the rules in [sync.md](sync.md).

## Importing from Notesnook

The format was read from Notesnook's source (`export-notes.ts` and the templates in `packages/core`) in December 2026. The tests use a zip made after it, **not a real export**. To try one, without its content being printed:

```powershell
$env:SELENOTE_EXPORT = 'C:\path\to\export.zip'; go test ./internal/notesnook -run TestRealExport -v
```

- Notebooks are folders. A note in two notebooks is written twice, and the import joins them.
- Links to attachments look wrong for notes in folders, so they are found by the hash in their name.
- A link to a note that is not in the export becomes plain text, a color with a name of its own becomes a tag, and the notes of `_archive` go to the archive.
- Importing again skips the notes that are unchanged.
- Languages of code blocks, alignment, highlights, and the color, font and size of text are kept, though NSGo's HTML reader drops the first two: `page.go` marks the blocks and puts them back.

## Backups

- A copy is made with `VACUUM INTO` on a read-only connection of its own. Copying the file would miss what is still in the `-wal` file.
- It is written as `.part` and renamed, and old ones are removed only after that. Only files with this device's tag in their name are removed, so two devices can share a folder.
- An automatic backup is left out when nothing changed (`vault.State`), or equal copies would push out the older ones that differ.
- Backups are made only while the vault is unlocked: the folder and the schedule are sealed in it. One is due by the calendar day, checked at unlock and every hour.
- Restoring into an open vault only adds: missing notes come back, and for a changed note the backup's text joins its versions. Notes in a backup are never matched to a server's revisions.

## Export

`internal/archive` writes a zip with a page for each note, an index, the attachments, and `data.json`, which alone is read back. Notes in the trash go to `Trash`, archived ones to `Archive`. A note in several notebooks has one page, in the first one's folder.

- The pages have no scripts and load nothing from the web. Pictures there become links.
- The zip is written in the chosen folder as `*.part` and gets its name once it is whole. A crash can leave the `.part`, which is not encrypted.
- Old versions are left out. An attachment that has not arrived on this device is reported.
- Never remove or rename a field of `data.json`. For a change that older versions cannot read, raise `version`.

## Speed

`go test ./internal/vault -run '^$' -bench .` measures a vault of 5,000 notes of about 2 KB. On a Ryzen 7 8845HS in December 2026: unlock 167 ms including Argon2, search 1.6 ms, save 0.06 ms.

## Known gaps

- The recovery key cannot be shown again, only replaced.
- Preferences belong to one device and do not sync.
- An attachment can be saved as a copy, not opened directly: that would leave it unencrypted in a temporary folder.
- Tabs are forgotten when the vault locks.
- A pasted picture is kept as a PNG of up to 48 MB, NSGo's limit for the clipboard. A photo copied as a picture can be larger than its JPEG file.
- Text pasted from a web page can lose a space that stands alone between two formatted words, because of NSGo's HTML reader. Copying inside Selenote loses nothing.
- Which notebooks and sections are folded is forgotten when the app closes.
- A tag cannot be made in the sidebar, only in a note.
- NSGo's own few words, such as those of its color picker, stay English in Indonesian. The system's dialogs follow Windows.
- The search of the settings knows its extra words in English only.
- The setup has no Windows code signature, so Windows warns at the first install. Updates carry a signature of our own: [releases.md](releases.md).
- While the server has no room and this device has an attachment to send, it does not fetch those of other devices either: `Sync` fetches only after sending worked. They come once there is room.
- Only Windows has been tested.

## Spell check, themes and sizes

- Windows' own checker does the work (`internal/spell`), on this computer, on one thread that it stays on. Its list of added words is never used: that is a plain file. The user's own words are items of the kind `word` in the vault, and sync with it.
- The lines under words are drawn, not in the document.
- NSGo has no zoom of everything, only a scale for text (`SetFontScale`). Icons and gaps keep their size.
- A smaller picture replaces the original before it is encrypted. It is off at first, as the user chose.

## Languages

- `say`, `sayf` and `plural` (`lang.go`) look an English text up in `lang/id.json`. Write every text the user reads through one of them, in quotes: `TestLanguage` finds them in the code and fails for one without a translation, with other values in it, or not used any more. It cannot see a text that was written without them: look at the pictures `light-id` and `dark-id`.
- A list made before the language is known marks its texts with `later` and says them where they show. `sayAs` is for an English word with two meanings, such as Archive.
- NSGo's own catalogs were not used: each text would need a name, and NSGo has no Indonesian of its own.
- A change of language saves the open note first, and builds the window and the editor again. If the note cannot be saved, nothing is built anew.
- What the user wrote is never looked up. Tests and storage use names, never the texts.
- News in another language are `news/<language>/<version>.md`. Without one, the English shows.
- With the environment variable `SELENOTE_MISSING` set to a file, `TestLanguage` writes the texts without a translation there. The keys of `id.json` are sorted byte by byte and tell capitals apart ("New Note" and "New note"), which a PowerShell hash table does not.
- To add a language: a file beside `id.json`, its months in `useLanguage`, its name in `languages`, and `plural` if it has a form for many.

## One note by itself

- A page or Markdown for others has the note's title and text only: no tags, notebooks, color or dates. A link to another note becomes its text. The Selenote file is a full export of that one note, with the names of its notebooks, and without what they are about.
- A web page is one file with its pictures inside, which may load nothing (`default-src 'none'`). Pictures from the web stay links. Other attachments are only named.
- It asks for no password, unlike the export of everything: whoever is at an unlocked vault can read and copy the note as it is.
- **NSGo cannot print.** `printPanel` shows the page in a `core.WebView` and calls `window.print()` in it once the page is there. The engine's own print window opens inside the web view, which is therefore large, and can save a PDF. The view is `Incognito`, takes only `data:` as subresources, may go nowhere, and has a proxy that nobody answers at, so that the engine itself reaches nothing either. The page has an address, as WebView2 takes no more than 2 MB of HTML without one.
- A browser cannot hold a web view to a proxy, so `TestLook` draws the print dialog with its error.

## What's new

- `news/<version>.md` is built into the app. `news-seen` in NSGo's storage, which is not encrypted, holds only the last version whose news were shown. A new copy shows none.
- The sidebar has a button for new versions at its foot, which turns green with a notice above it when there is one. What's new opens from its dialog.
- **The app's menus do not show on Windows**, where no menu bar is seen in the window. What is only in `menu()` cannot be found there: give it a button too.

## Tests that stop, back up or restore the server

`servertest.Run` returns a server with `Stop`, `Start`, `Backup`, `Restore` and `CopyBack`, also in WSL. For more than 30 sign-ins a minute, start it with `-trust-proxy` behind `newFlaky` of `internal/vault/restored_test.go`, which can also cut requests off. `Again` runs it with other flags from then on: `-min-free-mb 1000000000` makes it take any disk for full.

`servertest.RunOld` runs an older server. `SELENOTE_OLD_SERVER_DIR` names a checkout of it, such as a `git worktree` of `d7bd475`, the last one without sessions that can be listed. Without it `TestOldServer/real` is skipped.

## Tests with a server in WSL

`SELENOTE_SERVER_WSL=Ubuntu` has `internal/servertest` run the server in that WSL distribution. `..\selenote-server\tools\wsl.ps1` sets it and runs these tests beside the server's own.

## Locked notes

The design is in [encryption.md](encryption.md).

- The editor and `internal/notedoc` do not know the document type of a sealed text. Only the vault opens one, so a sealed note never reaches an editor: `lockedPage` stands in its place.
- Locking and unlocking count as a change of the note, so an editor that still has it the other way makes a conflict copy and cannot take the lock away. The dialogs are modal and save first, so nothing is typed meanwhile.
- `closeLocks` in the app waits while something is at work, files are being attached, or saving fails, and tries again at the next look, every 10 seconds.
- "Use" is the last key press or pointer move anywhere while Selenote's window has the keyboard. After a longer gap, as when the computer slept, the first touch does not count: the locks close.
- `lockFields` draws one password field for each lock that must still open. The first has the test id `lock-password`, the next `lock-password-1` and so on. Work that opens locks passes them to `OpenLocks`, which opens all or none.
- With one lock that has no name, the texts speak of "locked notes" as in 0.8.0. `namedLocks` gives names only once there is something to tell apart.
- Whether locks must close by themselves is asked of the vault (`AnyLockOpen`), not of `s.locks`: a lock can be open after work that then failed.
- `tellLost` shows `panelLostLock` after a sync that dropped a change of a lock made here.
- Two notes can share an attachment. Locking one keeps the other's, and the copies that an open lock remembers count only while their file is there: 0.8.0 missed that and lost the attachment. `TestSharedAttachment` guards it.
- The export has version 4 only when a locked note is in it, so other exports still open in older versions.
- A preview vault has no password, so the pictures use `PreviewLock`.
