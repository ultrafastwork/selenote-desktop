# Development notes

## Setup on Windows 11

1. Go 1.27.5 or later: `scoop install go`
2. NSGo's tool: `go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest`
3. `nsgo doctor` says what this machine can build. Windows needs nothing but Go.

To upgrade NSGo, read its release notes first, then run `go get github.com/nsgo-dev/nsgo@latest`, `go mod tidy` and both kinds of tests.

## Trying sync

Run `go run ./cmd/sealnote-server` in `../sealnote-server`, then turn on sync in the app with `http://127.0.0.1:8787`, any email, your vault password and your recovery key.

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
- An attachment is an `image` node whose source is `sealnote-image:<id>` or `sealnote-file:<id>`. Copy and paste keep image nodes, and would lose a node type of our own.

## Importing from Notesnook

The format was read from Notesnook's source (`export-notes.ts` and the templates in `packages/core`) in December 2026. The tests use a zip made after it, **not a real export**. To try one, without its content being printed:

```powershell
$env:SEALNOTE_EXPORT = 'C:\path\to\export.zip'; go test ./internal/notesnook -run TestRealExport -v
```

- Notebooks are folders. A note in two notebooks is written twice, and the import joins them.
- Links to attachments look wrong for notes in folders, so they are found by the hash in their name.
- Links between notes become plain text, a color with a name of its own becomes a tag, and archived notes get the tag `archived`.
- Importing again skips the notes that are unchanged.

## Speed

`go test ./internal/vault -run '^$' -bench .` measures a vault of 5,000 notes of about 2 KB. On a Ryzen 7 8845HS in December 2026: unlock 167 ms including Argon2, search 1.6 ms, save 0.06 ms.

## Known gaps

- The recovery key cannot be shown again or replaced. Closing the app on that screen loses it.
- The trash is never emptied by itself.
- There is no export.
- A notebook cannot be moved into another one.
- An attachment can be saved as a copy, not opened directly: that would leave it unencrypted in a temporary folder.
- Tabs are forgotten when the vault locks.
- Pictures cannot be pasted: NSGo 0.7.0 declares `OnPasteFiles` on the editor and never calls it (0.8.0 does). Attaching and dropping work.
- Interface text is English only and not yet in NSGo's catalogs.
- Builds are not signed, and there is no updater.
- Only Windows has been tested.
