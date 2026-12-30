# Encryption

Implemented in `internal/crypt`. Not yet reviewed by anyone outside the project.

## Keys

```
password ──Argon2id──> master ──HKDF──> auth key ──> server, which stores its hash
                                 └────> wrap key ──> opens the vault key

recovery key (160 random bits) ──HKDF──> recovery auth ──> server, which stores its hash
                                   └───> recovery wrap ──> opens the vault key

vault key (256 random bits) ──HKDF──> notes key, files key, local key
```

- Argon2id: 3 passes, 64 MiB, 4 lanes, a random 16-byte salt per password. The app refuses weaker settings from a server, which could otherwise make the login key easy to attack.
- HKDF-SHA256 with a fixed context string for each key.
- The vault key is stored twice, encrypted under each wrap key. Changing the password or the recovery key replaces one copy and leaves the notes alone.
- Passwords are normalized to Unicode NFC.

## Notes

Each note is JSON, padded to a multiple of 256 bytes and sealed with XChaCha20-Poly1305 under a random 24-byte nonce. The associated data is `selenote/v1/note/<id>/<rev>`, so a server cannot swap two notes or relabel an old revision as a new one.

A blob is `nonce || ciphertext || tag`.

A notebook, a color, a shortcut to a tag and a replaced recovery key's copy of the vault key are sealed as a note is, so the server cannot tell them apart.

## Attachments

Each is padded and sealed whole under the files key, with `selenote/v1/file/<id>` as the associated data. The id is random, so equal files cannot be recognized. A file never changes. The server learns that something is an attachment, its size and when it came.

A file is written unencrypted only when the user saves a copy or exports the notes.

## On this device

`%APPDATA%` holds `vault.db` in the app's folder. Notes in it are the same blobs the server gets. The account's address, email and session token are sealed under the local key, and so are the old versions of notes, which never leave the device. In the clear are the KDF settings, note and attachment ids, which attachments an old version holds, when an attachment came, revisions and the sync cursor.

While unlocked, all notes are decrypted in memory, which is also what the search reads. There is no plaintext index on disk. The vault locks on request and after a time without input that the user chooses, from 1 minute to 1 hour, 10 minutes unless changed. A window hidden in the tray stays unlocked until then.

A reminder is sealed as a note is. While locked, the app remembers when reminders come, and nothing else of them. A notification is shown by Windows, which keeps it in its own list: it says only that there is a reminder, unless the user has chosen to see titles.

## Backups

A backup is a copy of `vault.db` made by SQLite, so it is encrypted exactly as the vault is and shows the same in the clear. It opens with the password or the recovery key the vault had when it was made. It also holds the account's session token, sealed; a vault made from a backup drops it and starts on this device alone.

The backup folder, the schedule and the time of the last backup are sealed under the local key, with `backups` as their name. A backup's file name shows when it was made and six random characters that stand for the device.

## What this does not protect against

- **Malware or someone at the unlocked computer.** They can read what you can. Go also cannot promise that keys and notes are wiped from memory after locking.
- **A weak password.** Whoever has the vault file or the server's database can guess offline. Argon2id slows this down and cannot prevent it.
- **A server that withholds changes.** It cannot forge or relabel notes, but it can stop sending new ones, or show a new device an old state.
- **Metadata.** See "What the server can see" in the server's `protocol.md`.
- **A stolen vault key.** Neither a new password nor a new recovery key replaces the vault key. An old one still opens a backup, an old copy of `vault.db` or of the server's database.
- **An export.** The zip is not encrypted.
