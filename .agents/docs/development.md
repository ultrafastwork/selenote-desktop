# Development notes

## Setup on Windows 11

1. Go 1.27.5 or later: `scoop install go`
2. NSGo's tool: `go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest`
3. `nsgo doctor` says what this machine can build. Windows needs nothing but Go.

To upgrade NSGo, read its release notes first, then run `go get github.com/nsgo-dev/nsgo@latest`, `go mod tidy` and both kinds of tests.

## Trying sync

Run `go run ./cmd/sealnote-server` in `../sealnote-server`, then turn on sync in the app with `http://127.0.0.1:8787`, any email, your vault password and your recovery key.

The vault is `vault.db` in the app's folder under `%APPDATA%`.

## NSGo findings (v0.7.0)

- `core.NewSignal` needs a comparable type. Slices take `core.NewSignalFunc(cx, v, nil)`.
- `ui` has no `Reason`: it is `base.Reason`.
- In real-window tests, a press while a dialog is still opening can miss its button. Advance the clock first.
- In tests, press `id:rich-editor-content` and type into `id:editor >> role:textbox`: the editor's inner parts ignore the view's test id.
- `-target web` runs in a headless browser, which SQLite cannot be built for. `internal/vault/preview_js.go` stands in for it, only there. The browser draws text and scroll bars a little differently from Windows.
- `ui.List` highlights whole rows. The group names are part of rows, so `noteRow` draws the selection itself.
- Pictures in a pasted page would load from the web by themselves. `notes.go` replaces their view.

## Speed

`go test ./internal/vault -run '^$' -bench .` measures a vault of 5,000 notes of about 2 KB. On a Ryzen 7 8845HS in December 2026: unlock 167 ms including Argon2, search 1.6 ms, save 0.06 ms.

## Known gaps

- The recovery key cannot be shown again or replaced. Closing the app on that screen loses it.
- There is no history of versions. The trash is never emptied by itself.
- No import from Notesnook, export, attachments, notebooks or note colors. Tags are part of each note; notebooks would need encrypted items of their own.
- Tabs are forgotten when the vault locks.
- Local pictures cannot be added.
- Interface text is English only and not yet in NSGo's catalogs.
- Builds are not signed, and there is no updater.
- Only Windows has been tested.
