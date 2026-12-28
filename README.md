# Sealnote

An end-to-end encrypted notes app for the desktop, written in Go with [NSGo](https://nsgo.dev). Notes are encrypted on your device and can sync through [your own server](../sealnote-server), which cannot read them.

```powershell
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
nsgo dev
```

Build the Windows app into `dist/`:

```powershell
nsgo build -target windows_x64
```

It has notebooks, tags, colors, favorites, attachments, version history, an import for Notesnook exports, and an export.

- [How the encryption works](.agents/docs/encryption.md)
- [How sync settles conflicts](.agents/docs/sync.md)
- [Development notes and known gaps](.agents/docs/development.md)

This is early software without an outside security review. Keep another copy of notes you cannot lose.
