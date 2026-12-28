# Sync

The unit is a whole note. The protocol is in `../sealnote-server/.agents/docs/protocol.md`.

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

Tags, the pin, the star and the trash count as content: pinning a note here while its text changes elsewhere also makes a conflict copy.

`Note.gen` covers the editor: it goes up when a sync replaces a note, so saving text that was typed over the older version makes a conflict copy instead of overwriting.

The app syncs after unlocking, 3 seconds after a save, and every minute.

Merging two edits of one note (a CRDT) was left out: it adds much complexity, and one person on a few devices rarely edits the same note at once.
