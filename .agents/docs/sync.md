# Sync

The unit is a whole note. The protocol is in `../selenote-server/.agents/docs/protocol.md`.

Each local note has `base`, the last revision seen on the server, and `edits`, the changes since. An edited note is sealed as revision `base + 1`, the number the server will give it, so the blob on disk is the one that is sent.

`Vault.Sync` pulls, then pushes, then pushes once more if conflicts left copies.

| Here | From the server | Result |
| --- | --- | --- |
| Unchanged | New revision | Theirs replaces it |
| Edited | Same content | Taken as synced |
| Edited | Different content or deleted | Theirs replaces it, ours becomes a new note marked "(conflict copy)" |
| Deleted | New revision | Theirs comes back |
| Edited while a push runs | Push accepted | The rest is sealed again for the next revision |
| Any | Revision lower than `base`, or a blob that does not open | Sync stops with `ErrTampered` |

Tags, notebooks, the color, the pin, the star and the trash count as content: pinning a note here while its text changes elsewhere also makes a conflict copy.

A notebook is an item too, with `kind` `notebook`, its name as the title and its description as the text. Of two changes to one the server's stays, without a copy. Deleting a notebook leaves its id in its notes, where it counts for nothing.

Two devices can put two notebooks into each other. All code that walks notebooks must end there: `shelve` shows the first of them at the top, from where one can be moved out again.

The default notebook, where new notes go, is an item with `kind` `default` and the notebook's id as its `parent`. If two devices each made one, the one with the lower id counts, and a change goes into both. 0.1.1 keeps the item and does not use it.

A shortcut to a notebook is the notebook's pin. A tag exists only in notes, so a shortcut to one is an item with `kind` `tag` and the tag as its title. Two devices can each make one for the same tag: they show as one, and removing the shortcut deletes both.

Whether a note is archived or read-only is an item beside it (`internal/vault/flags.go`), with `kind` `archived` or `readonly`, the note's id as its `parent`, and `pinned` for yes. It is not a field of the note: 0.1.1 drops fields it does not know when it saves a note. That version was tried with such items and keeps them through edits, syncs and backups. It shows archived notes among the others and lets read-only ones be changed. An item that says no stays, so that changing back and forth makes no new ones. As with notebooks, the server's side of two changes stays. Marking a note this way never makes a conflict copy of it.

A reminder (`kind` `reminder`) and the day a note expires (`expires`) are such items too (`internal/vault/dates.go`). What they say is JSON in the `title`, a field that every version keeps: `at`, and for a reminder `every` and `done`. If two devices each made one, the first by id counts, on all devices. A repeat that a version does not know counts as no reminder. The code of 0.2.0 to 0.6.0 kept them through edits, syncs, reopening and restoring a backup.

A color the user made is an item with `kind` `color`, its name as the title and its value, such as `#00897b`, as the color. A note has the item's ID as its color, where the usual colors have a name. Deleting one leaves its ID in its notes, where it counts for nothing, so no note changes. Tried with the code of 0.1.1 to 0.3.1: they keep both through edits, syncs, backups and restores, and show the note as one without a color.

**New marks of a note must be stored in this way too, until no device runs 0.1.1.**

## The recovery key

A device opens its own copy of the vault key with the recovery key, so all of them must learn of a new one. `ReplaceRecovery` pulls, tells the server, then saves an item with `kind` `recovery` whose `doc` is the newly wrapped vault key. Each device that pulls it puts it in place of its own copy. The server's answer is not used for this, because it is not sealed: a hostile server could break recovery with it.

Until a device has synced, the old key still opens its copy, but the server refuses the old key. If two devices replace the key within seconds, the server and the item can disagree. Replacing it once more mends that.

## Attachments

Every device keeps every attachment. When notes or attachments have changed, a sync lists the server's files, sends those its notes name and the server lacks, pushes the notes, then fetches what is missing here. This mends itself: whichever device has a needed file sends it again.

- Here, a file that no note and no old version names is removed at an unlock, a day after it came.
- On the server, one that no note names is removed 7 days after it came. The delay covers a note still on its way from another device.
- A file that cannot be sent, as on a full server, does not hold back the notes.

## Versions

Old versions stay on the device that saw the change. One is kept when a note changes after 5 minutes of rest or 5 minutes of writing, when most of its text goes, and before a restore. The newest 50 stay. Deleting a note for good deletes them.

## The editor

`Note.gen` covers the editor: it goes up when a sync replaces a note, so saving text that was typed over the older version makes a conflict copy instead of overwriting.

The app syncs after unlocking, 3 seconds after a save, and every minute.

Merging two edits of one note (a CRDT) was left out: it adds much complexity, and one person on a few devices rarely edits the same note at once.
