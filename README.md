# Selenote

An end-to-end encrypted notes app for the desktop, written in Go with [NSGo](https://nsgo.dev). Notes are encrypted on your device and can sync through [your own server](https://github.com/ultrafastwork/selenote-server), which cannot read them.

```powershell
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
nsgo dev
```

Build the Windows app into `dist/`:

```powershell
nsgo build -target windows_x64
```

It has notebooks, tags, colors, favorites, attachments, version history, an import for Notesnook exports, and an export. With sync it lists the devices that are signed in, can sign one out, and can delete the account.

It checks for a new version once a day and updates itself. Each one must carry [the release key's signature](.agents/docs/releases.md).

- [How the encryption works](.agents/docs/encryption.md)
- [How sync settles conflicts](.agents/docs/sync.md)
- [Development notes and known gaps](.agents/docs/development.md)

This is early software without an outside security review. Keep another copy of notes you cannot lose.

## License

Selenote is [fair source](https://fair.io): it is licensed under the [Functional Source License 1.1, with Apache 2.0 as the future license](LICENSE.md) (FSL-1.1-ALv2). You may use, read, change and share it for any purpose except a competing commercial product or service. Each release also becomes available under the Apache License 2.0 two years after it is published.
