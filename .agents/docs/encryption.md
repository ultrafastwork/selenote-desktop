# Encryption

Implemented in `internal/crypt`. Not yet reviewed by anyone outside the project.

## Keys

```
password ──Argon2id──> master ──HKDF──> auth key ──> server, which stores its hash
                                 └────> wrap key ──> opens the vault key

recovery key (160 random bits) ──HKDF──> recovery auth ──> server, which stores its hash
                                   └───> recovery wrap ──> opens the vault key

vault key (256 random bits) ──HKDF──> notes key, files key, local key, devices key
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

## Names of devices

The name of a device, as Windows has it, is cut to 200 bytes, padded, and sealed under the devices key (`selenote/v1/devices`) with `selenote/v1/device` as the associated data. The server gives the sealed names back in its list of sessions.

The name is not bound to its session. So a hostile server can swap the names in the list, but it makes the list anyway and could leave a device out. It cannot read a name or make one up. The list is a help for the user, not proof of who has access.

## On this device

`%APPDATA%` holds `vault.db` in the app's folder. Notes in it are the same blobs the server gets. The account's address, email, session token and which restore of the server it knows are sealed under the local key, and so are the old versions of notes, which never leave the device. In the clear are the KDF settings, note and attachment ids, which attachments an old version holds, when an attachment came, revisions and the sync cursor.

While unlocked, all notes are decrypted in memory, which is also what the search reads. There is no plaintext index on disk. The vault locks on request and after a time without input that the user chooses, from 1 minute to 1 hour, 10 minutes unless changed. A window hidden in the tray stays unlocked until then.

A reminder is sealed as a note is. While locked, the app remembers when reminders come, and nothing else of them. A notification is shown by Windows, which keeps it in its own list: it says only that there is a reminder, unless the user has chosen to see titles.

## Backups

A backup is a copy of `vault.db` made by SQLite, so it is encrypted exactly as the vault is and shows the same in the clear. It opens with the password or the recovery key the vault had when it was made. It names the account, sealed, but has no session of it, so it opens no way to the server. Backups made by 0.7.0 and before do have the session's token, sealed: a new password ends that session. A vault made from a backup drops the account and starts on this device alone.

The backup folder, the schedule and the time of the last backup are sealed under the local key, with `backups` as their name. A backup's file name shows when it was made and six random characters that stand for the device.

## Locked notes

Notes are locked with a **lock**, which has a password of its own. There can be several, and each locked note names its lock:

- The **main lock** is what a note gets unless the user chooses another. For most people it is the only one.
- **Further locks**, with names such as "Finance", are for one note or for many. A note that needs a password of its own gets a lock that only it uses. Opening one lock opens no other.

One password for each note was left out: five notes of one kind would need five passwords. Notesnook has one password for all locked notes.

0.8.0 shows and makes the main lock only, in a format made for several. Further ones came with 0.9.0: see [Further locks](#further-locks). `internal/crypt/lock.go` has the keys, `internal/vault/locks.go` the rest.

```
lock password ──Argon2id, HKDF──> lock wrap key ──> opens the lock key

lock recovery key ──HKDF──> key pair ──> the private half opens the lock key of every lock

lock key (256 random bits) ──HKDF──> locked text key, locked files key
```

- One **lock recovery key** serves all locks. Each lock key is also sealed to its public half (`nacl/box` of `golang.org/x/crypto`), so a further lock can be made without typing it. The public half is kept sealed under the lock key: else someone with the vault open could put their own in its place, and read what is locked later. So making a further lock needs an open one.
- A locked note's text is sealed under the lock key first, and then as part of the note under the notes key, as today. The existing keys and labels do not change; the new ones get labels of their own.
- A lock is an item of a new kind, `lock`, beside the notes, with the wrapped copies of its key. It syncs and is in backups. Changing the lock password replaces one copy and touches no note. The item is never deleted while a note needs it.
- A lock password has the same minimum length as the vault's and must differ from it.
- An opened lock closes with the vault, on request, and after 5 minutes without use, which can be changed. Whatever was typed is saved first.

**Protects:** the text, its attachments and its old versions, from someone who has the vault open or knows its password.

**Does not protect:**

- The title, tags, notebooks, color, dates, reminder, and how many attachments there are. The title stays readable so that lists, links and older versions keep working. The dialog must say so.
- Anything while the lock is open, or against malware.
- Copies from before the note was locked: old backups, exports, devices that have not updated, and an old copy of the server's database. Locking cannot reach them.
- A weak lock password. Whoever has the vault open can guess it offline.

**If the lock password is lost:** the lock recovery key, shown once when the first lock is made, sets a new one. It opens every locked note, so it belongs away from the computer. The vault's own recovery key does not open locked notes. **With both lost, the locked notes are gone for good, and nobody can bring them back.** The other notes are not affected.

| Where | What happens |
| --- | --- |
| Older versions | The locked text is a document type they do not know. They say "This note cannot be shown" and never write it, so nothing is lost. They can still change its title, tags and place, or delete it. They keep the `lock` item as one of an unknown kind. |
| Sync | Works as today, and the server learns nothing new. An edit on two devices makes a conflict copy that is locked too and opens with the same password. A device that runs an older version keeps the unlocked text among its own old versions as the locked note arrives. An updated one hides those at once and seals them when the lock is next opened there. **So update all devices before locking the first note.** |
| Backups | New ones hold the note locked, with the `lock` item. They open with the lock password of that time. Backups from before still hold the text under the vault password alone. |
| Export | Of everything: locked notes stay locked, with the wrapped lock key beside them, unless the user gives the lock password and asks for them in the clear. `data.json` gets version 4, which older versions refuse. An export made by an older version has no lock key in it: imported there, the copy of such a note is empty, while the original stays. One note alone, and printing, need the lock open. |
| Search | Finds the title only, also while the lock is open. The text of locked notes stays out of the search and of "linked from". |
| Version history | Locking seals the versions on this device again under the lock key. They show only while the lock is open. |
| Attachments | A file never changes, so locking writes each again under a new ID, sealed under the lock key and then as today. The old ones go once no other note or version uses them; on the server that takes the usual 7 days. The list shows them without a name while locked. |
| Reminders | They come as before. The notification never has the title of a locked note, whatever the setting. Expiring puts the note in the trash still locked. |

Four ways to lose text that the format avoids. Keep it so:

- `Tidy`, and older versions on the server, remove files that no note names. The IDs of a locked note's attachments therefore stay readable outside the sealed text.
- Duplicating, conflict copies and importing give a note a new ID, in older versions too. The sealed text is therefore bound to a random ID of its own, not to the note's.
- Importing also gives attachments new IDs, which cannot be written into a sealed text. The text names them by their place in the readable list.
- Sealing makes a text longer by a third, and an item may have 4 MiB. A note that would not fit is refused before anything is changed.

Two limits: links to other notes inside a locked text keep their old IDs when it is imported into another vault, so they lead nowhere there. And when a note is locked on one device while another changes it, the conflict copy with that change has no lock.

What was made by this code was restored, synced, renamed, duplicated and backed up with the code of 0.2.0 to 0.7.0 on 2026-12-30. Afterwards every text, attachment and version opened again with the lock password, and with its recovery key.

## Further locks

What was agreed: locks with names, such as "Finance", for one note or many; the user chooses the lock when locking a note, and gets the main one unless they do; opening one opens no other; one recovery key for all of them; making a further lock needs an open one; a note can go from one lock to another, and a lock can be renamed.

- **The main lock** is the oldest one, `Locks()[0]`. 0.8.0 takes it for newly locked notes too. A lock that is made or imported gets a time after all that are here, so a clock that is behind cannot make it the main one.
- **The name** is the item's `Title`, which 0.8.0 keeps as it changes a password. A new field in `lockParts` would be lost then, and a higher `lockVersion` would shut 0.8.0 out. It is readable while the vault is open, as titles are, and stands readable in an export. A lock without a name shows as "Main lock" or "Other lock". Renaming needs no password.
- **The recovery key**: `AddLock` reads the public half under an open lock and seals the new lock's key to it. Nothing needs to be typed or noted again.
- **Two locks cannot have the same password**, or nobody could tell which one a password is meant for. A new password is tried on all other locks, which costs one Argon2id run for each.
- **A new recovery key** asks for the password of every lock and changes all of them in one transaction. A lock whose password is lost can be left out, after a question that names it: else one lost password would keep the others from ever getting a new key. The old key goes on opening that one.
- **Never assume that one key opens all.** 0.8.0 on another device replaces the key of one lock only, and two devices that each made a first lock before syncing have two keys. The settings say so once the locks that differ are open: before that nobody can know.
- **Moving a note** needs both locks open. The text, the attachments and the versions are sealed again in one step, or nothing changes. Versions that another device keeps stay under the lock they had, and are sealed again there once both locks are open.
- **An export** writes in the clear only the notes of the locks whose password was typed for it, whatever else is open.
- **Closing** closes all locks at once. A locked note's page names its lock; the row in the list does not.
- **Deleting a lock** is not offered: a note in the trash, a version, or another device could still need it.

If a lock is changed on two devices before they sync, the server's side stays, as for every item that is not a note. The other password or recovery key is then void, and the app says so: someone may have thrown the old key away.

Tried with the code of 0.2.0 to 0.8.0 on 2026-12-31: two locks, one named, with attachments, versions and a note moved each way, taken through edits on a second device, syncs, reopening, backups and restoring old over new. 0.8.0 also changed the password of the named lock, replaced the key of the main one, locked and unlocked notes, and imported and exported both locks. Every text, attachment and version opened afterwards. The names stay, except through an export written by 0.8.0. In 0.8.0 itself a new lock cannot be told from the main one, so the dialog says to update all devices first.

## What this does not protect against

- **Malware or someone at the unlocked computer.** They can read what you can, except locked notes whose lock is closed. Go also cannot promise that keys and notes are wiped from memory after locking.
- **A weak password.** Whoever has the vault file or the server's database can guess offline. Argon2id slows this down and cannot prevent it.
- **A server that withholds changes.** It cannot forge or relabel notes, but it can stop sending new ones, or show a new device an old state.
- **A server that claims to have been put back to a backup.** It can have the devices ask, and once the user agrees, make them send all notes again, sealed, and make extra copies. It cannot take a newer note away from a device or read one. A restore also brings back the password and recovery key from the time of the backup: whoever knows an old password can sign in again until it is changed.
- **Metadata.** See "What the server can see" in the server's `protocol.md`.
- **A signed-out device.** Signing it out stops its sync and erases nothing. It keeps its notes and the vault key.
- **Copies of a deleted account.** Backups of the server keep it, sealed, until they are deleted in their turn. A server put back to one of them has the account again.
- **A stolen vault key.** Neither a new password nor a new recovery key replaces the vault key. An old one still opens a backup, an old copy of `vault.db` or of the server's database.
- **An export.** The zip is not encrypted.
- **Traces of what was replaced.** `secure_delete` clears the old blob of a changed or deleted note from `vault.db`, and closing the vault empties the `-wal` file. Versions up to 0.7.0 left such blobs in the file, still encrypted: the first lock after them writes the file anew. The disk itself, above all an SSD, may keep old blocks. Old versions of notes are not padded, so the file shows their exact length.

# Proposal: more privacy (NOT BUILT)

**Nothing from here on exists in the code.** Written on 2026-12-30. Feature 1, locked notes, is built and described above; features 2 and 3 still wait for the user. What is said of older versions was read in their code and must be tried with v0.2.0 to the latest before anything is built, as [development.md](development.md) says.

| Feature | Protects against | Size | Suggestion |
| --- | --- | --- | --- |
| 2. Two-step login for sync | Someone elsewhere who learned the vault password | Medium, server and desktop | Build when the server is deployed |
| 3. Security key | Depends on how it is used, see there | Medium to large, Windows only | Wait until there are two real keys to test with |

## 2. Two-step login for sync

After the password, the server asks for a six-digit code from an authenticator app (TOTP). It is asked for only where a device signs in: a new device, or one whose session ended.

This is a rule that the server enforces, **not encryption**. The server must know the secret behind the codes. The code keeps the server from handing the encrypted notes and the wrapped vault key to someone who has only the password.

**Protects:** against someone elsewhere who learned the email and the vault password.

**Does not protect:** the notes on a device; anyone who has the server's database or runs the server; a session that is already open; and against whoever has the recovery key.

**If the phone is lost:** devices that are signed in go on syncing, and the notes on every device open as before. Ten codes for one use each, shown when it is turned on, replace the phone. Without those, the recovery key turns it off, and whoever runs the server can do so with a command there. No note can be lost by this.

| Where | What happens |
| --- | --- |
| Older versions | Signed-in devices go on. A new sign-in fails with the server's own words, which say to update: the answer must be a 403, as a 401 would show as a wrong password. An older server refuses fields it does not know, so the app sends a code only when asked for one. |
| Sync | No change after signing in. |
| Backups | A restored vault is on its own and signs in anew, with a code. A backup from 0.7.0 or before holds a session that needs none, until a new password ends it. |
| Export, search, version history, attachments, reminders | No change. |

For the server:

- Wrong codes need a limit of their own, counted only after a right password. Today's 10 tries a minute would allow about 14,000 guesses a day at a million codes.
- A code counts once. Turning the second step on or off asks for the password and a code.
- It gets a table of its own, as the server cannot yet migrate one that exists.
- The list of sessions, with a way to end one, is there since 0.11.0.

**Size: medium.** New requests, a table and limits on the server; three dialogs and a page of settings here. **It is of no use before a server is deployed.**

## 3. Security key

**What Windows has.** `webauthn.dll` talks to keys such as a YubiKey by USB or NFC, shows its own dialogs, and can return a secret that only that key can make (`hmac-secret`, also called PRF). Returning it needs version 4 of that API, by [Microsoft's header](https://github.com/microsoft/webauthn/blob/master/webauthn.h). A current Windows 11 answered version 9.

**What NSGo 0.8.0 has.** Nothing for security keys. It can ask Windows Hello, but gets only a yes or no, from which no key can be made: a changed program could skip the question. What it does have is the window's handle, which `webauthn.dll` needs. So Selenote can call Windows itself, without cgo, as `internal/spell` does.

**What is missing.** No call was tried with a real key. A test without one can only pretend, and an agent cannot touch a key. A key without `hmac-secret` cannot be used, and must be refused when it is added. macOS and Linux would each need work of their own.

There are three ways to use one:

| Way | Gain | Price |
| --- | --- | --- |
| A. The key **or** the password opens the vault | Convenience, and so a longer password. It is one more way in, not more protection | Low. The password works as before |
| B. The key **and** the password | Real protection for a stolen `vault.db` or backup with a weak password | High. Older versions say "wrong password". Signing in to sync and new devices need the key too |
| C. The key as the second step for sync | Cannot be phished, unlike a code | Needs feature 2 and a server |

A is the one to start with. The vault key is wrapped once more, under a key made from the security key's secret, in a row of its own in `vault.db`. The key's PIN is always asked for.

**A protects** nothing that the password does not. It helps against someone who watches the password being typed, if it is typed less. **It does not protect** against a weak password, malware, or someone who has the key and its PIN.

**If the key is lost:** the password still opens the vault in A. Remove the key in the settings. An old backup still opens with it and its PIN, as neither removing it nor a new password replaces the vault key. In B, the recovery key would be the only way back in, so B should not be offered without a second key.

| Where, for A | What happens |
| --- | --- |
| Older versions | They ignore the row and open with the password. |
| Sync | The key belongs to one device and is added on each. The server learns nothing. |
| Backups | They hold the row, so the key could open them too. `State` must count it, or adding a key makes no new backup. |
| Export | Exporting everything goes on asking for the password. |
| Search, version history, attachments, reminders | No change. |

Windows Hello offers the same kind of secret on recent versions of Windows, which would need no extra key. That was not tried. It is not suggested: a short PIN of Windows would then open the vault.

**Size: medium for A, large for B.** C is small once feature 2 exists.

## Order

1. Two-step login, together with deploying the server.
2. A security key by way A, once there are two keys to test with. Then C. B only if it is asked for.

Still open: whether the user has a security key.
