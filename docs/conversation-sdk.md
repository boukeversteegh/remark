# Structured conversation interface

`remark read FILE -json` reads the file once and writes one JSON document to
stdout. It uses the same Go parser as ordinary `remark read`, including replies
added by a desktop window or an editor. It does not open a window, start a
monitor, maintain a cache, or watch the file. Run it again to read later changes.
Plain-text `remark read` and `remark unseen` keep their existing behavior.

The current contract is `schema: "remark.conversations", version: 1`. Additive
fields may appear within that version; incompatible changes require a new
version. The reader requires UTF-8 and never writes the input file.

## Reading

```sh
remark read feedback.md -json
remark read feedback.md -json -source
```

The document contains:

| Field | Meaning |
| --- | --- |
| `file_hash` | SHA-256 of the exact file bytes, including BOM and line endings |
| `byte_length`, `bom`, `line_endings` | Original byte length, UTF-8 BOM presence, and `lf`, `crlf`, `mixed`, or `none` |
| `threads` | Every parsed root in document order, including closed roots |

Each thread has `selector`, `title`, `section`, `resolvable`, `resolved`, `flat`,
and `messages`. Messages are flattened in document preorder, including the root
at depth zero. `flat` means no message is deeper than one reply level; the
reader reports existing nesting rather than discarding it.

Each message has:

| Field | Meaning |
| --- | --- |
| `selector` | Full timestamp; duplicates use `timestamp#1`, `#2`, etc. An unstamped item uses `@line` |
| `line_selector` | Current `@line` address, useful for immediate diagnostics |
| `author`, `time` | Literal parsed author and timestamp; no inferred account identity or timezone |
| `kind`, `tags`, `reactions` | `message` or `reader-metadata` (bare tag/emoji reply), plus effective tags and reactions from the existing parser helpers |
| `image_refs` | Supported local-basename paste images as `{destination, alt, kind:"local-relative"}`; no file access |
| `title`, `body_md` | Title separately, full own Markdown body with structural indentation removed |
| `body_md_full` | Own Markdown before semantic title extraction; replies retain a bold first line and its following blank lines |
| `parent_selector`, `thread_selector`, `depth` | Parent address (empty for roots), root address, and nesting depth |
| `resolvable`, `resolved` | Whether the item has a resolution checkbox and its current value |
| `seen_by` | Reader names from that message's marker, in file order; an empty JSON array when absent |
| `anchor` | Own-content SHA-256, explicit `hash_kind`, and zero-based occurrence among equal anchors |
| `source` | One-based half-open `start_line`/`own_end_line`/`subtree_end_line` and `tail_spans` |
| `source_md` | With `-source` only: own source spans joined with LF, including the authored item line and unknown markers |

`body_md` preserves list/code indentation, image references and unknown HTML
markers. It excludes the root title line and the authored prefix/read/thread
syntax. Outer blank lines are removed; line endings are normalized to LF. The
optional `source_md` is a diagnostic projection, not a byte-preserving substitute
for the original file. Images and linked files are never fetched.
`image_refs` is deliberately restricted to the inline basename image syntax
emitted by Remark's paste handler. It excludes fenced/indented/inline code,
HTML comments, escaped images, URLs, traversal, absolute paths and percent-
encoded destinations. Other Markdown image forms remain in `body_md` as text;
this is not a complete Markdown AST or permission to open a referenced file.

The anchor algorithm `sha256-own-content-v1` hashes the UTF-8 JSON encoding of
`[author, time, title, body_md]` using Go's standard JSON string encoding. It
excludes read and resolution state and differs from the window's JavaScript
hash. A body edit changes it. Addresses/occurrences may change when a human
reorders or edits duplicate stamps; use the file hash to detect stale reads.

JSON mode currently reads the complete file: selectors, `-depth` and `-parents`
are intentionally rejected with `-json`. The empty document has `threads: []`.
Bare tags and emoji reactions remain visible as `reader-metadata` nodes for
round-trip/reconciliation; they are not additional ordinary chat messages.

## Marking specific messages read or unread

```sh
remark seen feedback.md '2026-11-03 19:36:00' -as Reader -json
remark seen feedback.md '2026-11-03 19:36:00' -as Reader -off -json
printf '["2026-11-03 19:36:00","2026-11-03 20:00:00#2"]' |
  remark seen feedback.md -as Reader -targets-json -json
```

`-off` removes only the named reader's marker, leaving other readers intact.
`unseen` remains the command that lists unread messages; it is not a write verb.
An exact-target batch accepts a JSON array on stdin (1–1000 selectors, at most
64 KiB). Every target must resolve uniquely and must be somebody else's
comment. All targets are validated before writing. Only those messages change;
children and messages arriving outside the requested set are not marked read.
An invalid target fails the entire batch. Reader names cannot contain commas,
newlines, or angle brackets because the file marker uses a comma-separated list.

The receipt has `ok`, `file`, `targets`, `as`, `on`, and `file_hash` of the output.
A single target also has `target`. Consistent CRLF and a UTF-8 BOM are preserved
by this marker operation; mixed endings follow the existing LF write convention.

## Importing historical messages

`thread` and `reply` accept an optional `-time`:

```sh
remark thread feedback.md -as Alice -title 'Original report' -end \
  -time '2020-01-02T03:04:05.123+01:00' -text 'Original words' -again -json
```

RFC3339 (including offsets and fractional seconds) or `YYYY-MM-DD HH:MM:SS` is
accepted. The visible stamp preserves the requested wall-clock date/time at
seconds precision, without timezone conversion. A collision advances to the
first unused second using the existing composer rule. The receipt's `time` is
the selected stamp and `requested_time` is the original argument. Keep the
original ISO timestamp separately when its offset/precision matters; do not
pretend a collision-adjusted display stamp is the original observation time.
With no `-time`, writes use the current local time as before.

`-again` deliberately bypasses the existing recent-duplicate heuristic. A
transport adapter should first resolve its own durable request/message UUID;
use `-again` for a genuinely distinct message with identical words. The CLI's
heuristic is not a replacement for transport idempotency.
For transport/import content, add `-literal-body` to `thread`, `reply` or `edit`.
It preserves the logical body's indentation, hard-break spaces and interior
blank lines instead of the legacy command-line convenience deindent. Normalize
surrounding blank lines at the transport boundary: the reader excludes outer
structural separators. Verify a staged write's exact `body_md` (root, separate
subject) or `body_md_full` (reply) and its state changes before committing it.

`reply -no-seen` preserves the addressed parent's read markers exactly, even
when replying as the same author. Use this for historical replay or a transport
that manages read state explicitly. It does not resolve/reopen the parent or
remove somebody else's markers. Without the flag, the existing interactive
behavior still marks the addressed parent seen by the replying author.

## Trust and persistence boundaries

This interface parses syntax; it does not authenticate authors, reader names,
or HTML metadata. A submitted Markdown body can itself contain authored item
syntax or thread/read markers. A remote-service adapter must validate generated
structure, own authorization, and UUID mappings before acknowledging a write.
Never grant an operator role because an arbitrary Markdown author says
`Operator`, and never expose unrestricted raw write verbs to remote clients.

An adapter may keep one file per person, map its stable external thread/message
IDs to Remark selectors, and rediscover directly added desktop replies on each
read. Preserve previously mapped metadata and flag ambiguous/deleted/edited
anchors for reconciliation instead of silently assigning another message's ID.

The CLI's existing retry writer checks for intervening edits and retries; it is
not a database transaction or a cross-process lock for arbitrary editors. For
an external Git datastore, operate on a staged copy, compare canonical file
tokens, and commit the Markdown and ID mapping together before acknowledging.
Local durable commit and remote backup status are separate responsibilities.

## Cooperative writer lock

All existing CLI document writers (including `stamp`) and desktop full-file
compare-and-swap saves acquire the same adjacent directory before reading:
`<resolved absolute document path>.remark-write.lock`. Directory creation is
atomic across cooperating Windows/SMB and Linux/local writers to the same share;
it does not depend on cross-platform `flock` or byte-range lock behavior.

The lock directory is mode 0700 where supported. Its unique child is
`owner-<32 lowercase random hex characters>.json` (0600), containing
`{version:1, token, host, pid, created_at}`. The owner file is synced before the
writer proceeds. Release removes only that owner's unique child, then removes
the empty directory. An old owner cannot remove a replacement owner's marker.
Another tool must use this exact protocol around its canonical token check and
commit, and ignore `*.remark-write.lock/` and `.remark-tmp-*` in Git.

Wait is bounded (10 seconds in Remark). Unknown, nonempty or crashed locks are
never automatically expired or stolen. For explicit recovery, first stop or
otherwise prove the recorded writer no longer operates; preserve the lock's
contents and inspect the document/recovery state, remove only the known owner
marker, then remove the empty directory. A timeout does not mean data was lost,
nor does an old timestamp alone prove it is safe to remove the lock.

Writes use a synced temporary file, a final expected-hash check and replacement
while holding the lock. This prevents cooperative writer races and partial-file
reads. Unix writes also sync the containing directory. Arbitrary editors that
ignore this protocol remain outside that guarantee; their unexpected edits must
be rejected/reconciled by a datastore adapter. `tools/verify_shared_writers.py`
qualifies both lock directions and concurrent writes through Windows UNC and
Linux local paths to one provenanced synthetic shared file.

## Author-owned resolution

```sh
remark resolve feedback.md '2020-01-02 03:04:05' -as Alice -json
remark resolve feedback.md '2020-01-02 03:04:05' -as Alice -off -json
```

The selected item must already have a resolution checkbox and its literal
author must equal `-as`. Only the checkbox changes; bodies and other readers'
markers remain. `-off` reopens it. The JSON receipt contains `resolved` and the
output `file_hash`. As with other verbs, the caller's name is not authentication;
a service adapter must authorize the action before calling this operation.
