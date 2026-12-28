# Sealnote Desktop: rules for AI agents

An end-to-end encrypted notes app. Notes live encrypted on this device and can sync through a server that cannot read them. The server is the repository beside this one, `../sealnote-server`.

## Stack

- Go (latest stable) and [NSGo](https://nsgo.dev/docs/) for a native interface: no webview, no cgo
- `base/richeditor` for the editor, whose documents are Tiptap-style JSON
- SQLite through `modernc.org/sqlite`
- `golang.org/x/crypto` for Argon2id and XChaCha20-Poly1305

NSGo is young and its API changes between releases. Read the version in use rather than guessing: `go doc github.com/nsgo-dev/nsgo/ui Button`, and the source, `examples/` and `skills/nsgo/SKILL.md` in the folder that `go list -m -f '{{.Dir}}' github.com/nsgo-dev/nsgo` prints.

## Layout

| Path | Role |
| --- | --- |
| `main.go` | Starts the app with its vault path |
| `state.go` | The app's state: unlocking, saving, sync timing, error texts |
| `screens.go` | Forms and dialogs |
| `notes.go` | Navigation, note list and tabs |
| `editor.go` | The open note |
| `list.go` | Which notes a section shows, in what order and groups |
| `organize.go` | Notebooks, colors and version history |
| `attach.go` | Attachments in the editor |
| `import.go` | The import dialog |
| `theme.go` | Colors, and the light and dark choice |
| `internal/crypt/` | All cryptography |
| `internal/vault/` | Local storage (`vault.go`), sync and account (`sync.go`), notebooks, versions and attachments |
| `internal/notesnook/` | Reads a Notesnook export into a vault |
| `internal/remote/` | HTTP client of the server |
| `internal/servertest/` | Runs the real server for tests |
| `.agents/docs/status.md` | **Read first:** current state, next task, to-dos |
| `.agents/docs/encryption.md` | The key design |
| `.agents/docs/sync.md` | How conflicts are settled |
| `.agents/docs/development.md` | NSGo findings, known gaps |
| `.agents/docs/pending-checks.md` | Checks waiting for a free computer |

## Commands

```powershell
nsgo dev                      # run with hot reload
gofmt -l .
go vet ./...
go test ./...                 # headless; sync tests need ../sealnote-server
nsgo test -target windows .   # the same UI tests in real windows, with screenshots in .nsgo/test
nsgo test -target web -run TestLook .   # screenshots from a headless browser, in .nsgo/test
nsgo build -target windows_x64
```

## Rules

- **Cryptography stays in `internal/crypt`** and uses the packages named above. Never write a primitive, and never change a context string or KDF constant without a migration: `TestKnownKeys` guards them.
- `encryption.md` changes together with `internal/crypt`.
- Never write a title, note text, password or key to a log, an error, NSGo's storage or a plain file.
- Signals and everything in `state` belong to the engine's goroutine. Slow work (Argon2, network, closing a vault) runs on a goroutine and comes back through `Post`: use `state.work`.
- Nothing may lose an edit. When two versions meet, both are kept.
- Write an attachment to a plain file only where the user says, through the save dialog.
- Do not load remote images or open links other than web and mail: either can reveal that a note was read, or do worse.
- Wire types in `internal/remote` follow `../sealnote-server/.agents/docs/protocol.md`.
- `nsgo test -target windows` opens real windows and takes the keyboard focus. Ask before running it: someone may be using the computer. `go test` opens none.
- After a change to the look, run `TestLook` and view its pictures. It opens no window.
- Put development notes in `.agents/docs/`.
