# Releases and updates

An installed copy asks `https://github.com/ultrafastwork/selenote-desktop/releases/latest/download/nsgo-update.yaml` once a day for a newer version. It downloads the setup, checks it, and installs it when the user quits. **Settings > Updates** shows this and can switch it off. The repository must be public for it: GitHub answers 404 for the files of a private one.

## The key

`nsgo-update.yaml` is signed with an Ed25519 key and holds the SHA-256 of the setup. The public half is `updates.key` in `nsgo.yaml`, built into the app, which refuses anything else.

- The secret half is only on the user's laptop, in `%USERPROFILE%\.selenote-release\selenote.secret`, readable by their account alone. `SELENOTE_RELEASE_KEY` can name another path.
- Never print it, commit it, put it in a command line, or upload it.
- **It needs an offline copy.** Without it no installed copy can be updated: a new key needs a new version that everyone installs by hand.
- Whoever has it, and can publish in the repository, can put any program on every user's computer.

## Publishing a version

1. Raise `version` in `nsgo.yaml`, write what is new for the user in `news/<version>.md`, run `.\tools\check.ps1`, commit and push.
2. Try it: `.\tools\release.ps1 -NoPublish` builds, signs and checks into `dist\<version>`.
3. Ask the user, then `.\tools\release.ps1`. If the network fails during the upload, a draft stays on GitHub: upload the missing file from the same build, compare all digests, then `gh release edit <tag> --draft=false --latest`. It takes the notes from `news/<version>.md`. The app shows them before the update, from the release, and after it, from the copy built in.

The user's own installed copy gets new versions from the updater, never from a setup run by hand.

If publishing itself fails, look at what is on GitHub (`gh release list`) before trying again. It failed once for 0.2.0 and once for 0.4.0, leaving nothing there, and worked the second time.

It refuses a tree with changes, a commit that is not on GitHub, and a version released before.

## Keep

- `id` and `updates.key` in `nsgo.yaml`: a change of either cuts off every installed copy. The id also names the folder of the vault.
- The names of the files in a release: the app and the install scripts look for them.
- `restartToUpdate` saves the open note first and does not restart if that fails.

The setup has no Windows code signature, which is a different thing: Windows shows "unknown publisher" at the first install. That needs a bought certificate.
