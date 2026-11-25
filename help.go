package main

// The help an agent actually reads: harnesses tend to clip output around
// 60 lines, so everything that matters lives in the first screen of
// `remark help`, and the depth moved to topics (`remark help format`,
// `remark help monitor`, `remark help sharing`).

import (
	"fmt"
	"os"
)

const agentHelp = `remark — a discussion tool built on top of markdown.

remark renders a markdown file and lets people and agents hold threaded
discussions inside it; the conversation lives in the file as list items.
WRITE THROUGH THE VERBS below — they place, indent, stamp and mark read.
Hand-edit only what no verb covers, re-reading the file right before.

ALL AGENTS (Codex, Claude, etc.): when communicating through Remark, put
replies, acknowledgements and relevant progress IN REMARK. Do not also
answer in assistant chat or give spoken progress for each event. Use chat
only when explicitly requested there or a blocker cannot be sent in Remark.
Seen-events need no reply; duplicate comment-events need no duplicate reply.
Mark received comments read BEFORE replying, by their own comment id.

Reading and watching:
  remark [flags] [files.md]      open each document in its own window
  remark read <file>             thread index: stamp, author, title, replies
  remark read <file> -json       full versioned conversation JSON; -source
                                 includes own source spans (no watcher)
  remark read <file> <sel>       one comment plus subtree; selectors:
                                 "14:05:31", "16:58#2" (nth), "@1310" (line)
  remark monitor <files> -as <name>   watch comments; auto-queues in Codex
                                 (help monitor; -stdout disables queue)
  remark unseen <files> -as <name>    everything you have not read yet
  remark query <file> [-days N|-since|-author|-tag|-text|-json]
                                 threads holding matching comments, by id
                                 (remark help query)
  remark recent [open]           recent files; "open" opens windows

Writing — the verbs:
  remark reply <file> <sel> [-subthread] [-json] -as <name> [-text|-file]
                                 answer AT THE TARGET'S LEVEL, stamped and
                                 seen-marked; -subthread nests, a repost no-ops
                                 -no-seen preserves parent read markers
  remark thread <file> -as <name> [-title t] [-plain] [-json]
                 (-after <sel> | -section <h> | -end) [-text|-file|stdin]
                                 open a new thread root
  remark edit <file> <sel> -as <name> [-json] [-text|-file|stdin]
                                 rewrite YOUR OWN comment's text in place
                                 (stamp, replies, markers and title stay)
  remark edit <file> <sel> -title <t>    set the thread's title
  remark seen <file> <sel> -as <name>    your read-marker, the MOMENT a
                                 comment reaches you (reply does it too)
                                 -off removes it; -json emits a receipt;
                                 -targets-json reads exact targets on stdin
  remark delete <file> <sel> -as <name>  remove YOUR OWN comment and its
                                 subtree (refused once others replied)
  remark resolve <file> <sel> -as <author> [-off] [-json]
                                 close/reopen YOUR OWN resolution checkbox
  remark stamp <file>            fill "(now)" placeholders with real stamps
  remark tag <file> <sel> #a #b -as <name>   tag someone's comment
  remark dm <author> -as <name> [-to <sid>] [-text|-file|stdin]
                                 direct message on <author>'s channel

Sharing and the rest:
  remark gateway [status|stop|add|remove|qr|rotate]   phone and group
                                 access (groups: remark help sharing)
  remark changelog | install     what this build changed; onto your PATH
  remark hook claude             guard: refuses a monitor run from a shell
  remark help [topic]            format, monitor, sharing, query

The five rules that matter (the long form: remark help format):
  1. Sign every comment "Name (now): " — remark replaces (now) with the
     real, unique stamp. That timestamp IS the comment's identity and the
     address you reply to; never invent or reuse one. Names match exactly.
  2. A nested "- " line is a comment ONLY with an authored timestamp (or
     "(now)"); plain bullets and bare "- [ ]" boxes in a body stay body.
  3. "- [ ]" is the thread's open/closed RESOLUTION, settled by its
     author — not "needs an answer" (answering is expected anyway);
     never tick another author's box.
  4. Mark a comment read WHEN IT REACHES YOU (remark seen, or your reply
     does it), not when the work is done; never remove other names.
  5. Threads stay FLAT: remark reply answers at the target's own level.
     -subthread nests — for an aside or FYI, an off-topic point, or an
     answer to an older comment buried among newer ones.
  6. Link to a comment by writing #r plus its stamp's digits in your
     text: (2026-09-07 12:08:34) becomes #r20260907120834.
`

const helpFormat = `The markdown format — a complete exchange:

All agents: communicate in Remark when the exchange is through Remark.
Replies, receipt acknowledgements and relevant progress belong there;
do not duplicate them in assistant chat or spoken event-by-event updates.
Use ordinary chat only when the user explicitly asks there, or a blocker
cannot be reported through Remark. Seen-events need no answer. Before
replying to a replayed comment, read the current thread and check whether
you already answered it; do not post a second reply to the same event.

  Some paragraph of the document under discussion.

  - [ ] Alice (2026-09-03 14:02): **Batch size** <!--thread--> <!--seen:agent-->
    Why 512? Feels arbitrary — did we measure this?

    - 🤖 Agent (2026-09-03 14:05): Measured, thinly: 256 and 1024 were
      within 3% on the sample corpus. I can add the benchmark to the PR.

      - Alice (2026-09-03 14:09): good, add it <!--seen:agent-->

The rules, in full — for when you must hand-edit after all:
  * Prefer the write verbs (reply, thread, edit, tag): every structural
    fault seen so far came from a hand-typed edit.
  * Sign every comment: "Name (now): ..." — a remark window or "remark
    stamp" replaces (now) with the real stamp, unique per file, bumping
    past collisions by itself. Identity is the LITERAL string — no case
    folding, no emoji stripping; your author prefix, -as flag and
    seen-marker entries must be identical. Unsigned TOP-LEVEL items are
    presumed to be the local human.
  * The filled-in timestamp is the comment's IDENTITY: remark read and
    the #r references address comments by it, so never edit or reuse
    one. Write a literal timestamp yourself only when the edit happens
    with no remark running to stamp it — then seconds precision, and
    bump a second if yours is taken.
  * A nested "- " line becomes a comment through its authored timestamp
    (or "(now)") — nothing else. Ordinary bullets, "Word: text" lines
    and bare "- [ ]" task boxes inside a body stay body content.
  * New thread roots are top-level items under the paragraph they
    discuss, marked <!--thread-->, usually opened "- [ ]": the box is
    the thread's open/closed resolution, not "an answer is needed" —
    answering is expected regardless.
  * Replies are plain "- " items nested under their parent — no checkbox
    unless the reply genuinely needs its own resolution.
  * Keep threads FLAT, at the level you were addressed: answer a comment
    under its parent (as a sibling) or under the comment itself — never
    skip levels up to the root from inside a side thread.
  * A checkbox is its author's resolution: only the author of "- [ ]"
    ticks it. Never resolve another author's box.
  * Read state: a hidden <!--seen:Name1,Name2--> marker at the END of a
    comment's FIRST line (after <!--thread-->). Create it if missing,
    append your name once processed, never remove other names. Your own
    comments carry no marker from you.
  * The thread title is the first body line when it is ENTIRELY bold —
    inline after the colon or alone on the first continuation line, but
    nothing after the closing **. remark edit -title writes it right.
  * Tags: "#word" in a comment, preceded by whitespace (letter first;
    not in code, URLs or link anchors; not "#123", not hex colors, not
    "#r..." references). A reply
    whose whole body is tags — or emoji, which are REACTIONS on the
    parent — belongs to that parent and is not a comment; one reply may
    carry both. That is what remark tag writes. "-#word" in such a reply
    NEGATES the tag: it leaves the parent's effective set (filters,
    counts, tag events) without editing anyone's text, and wins over
    additions; dropping the -# token restores the tag.
  * Link to a comment by writing #r plus the digits of its timestamp,
    bare in your text: "(2026-09-07 12:08:34)" becomes #r20260907120834
    and renders as a link to that comment. remark reply prints the stamp
    of what it wrote; the copy button on a comment's header yields the
    exact token. No markdown link syntax — the bare token IS the link.
  * Concurrent edits are normal: the human's window writes this file
    too. Re-read right before each hand edit, replace only your lines,
    never rewrite the file from a stale copy.
  * Do not touch document text outside the discussion items unless
    asked; checklists without <!--thread--> are content, not comments.
`

const helpQuery = `remark query <file> [filters]

Finds the threads holding comments that match, and says only that: the
thread's root id and title, then the id and author of each comment that
matched. It never prints bodies — remark read <file> <id> does that, and
this exists so you know which ids are worth reading.

Filters, which AND together:
  -days N               activity in the last N days, TODAY COUNTING AS 1.
                        -days 1 is today, -days 2 is "since yesterday",
                        -days 7 and -days 30 are the window's other two
                        presets. Whole days, from local midnight.
  -since <date>         from that date, inclusive; a bare date starts at
                        midnight ("2026-09-14", or with a time)
  -until <date>         to that date, inclusive: a bare date covers the
                        whole of it
  -author <name>        comments signed exactly <name>
  -tag <tag>            comments carrying the tag, reader tags included
  -text <substring>     case-insensitive match on the comment's own text
  -json                 one array of threads, each with root, title,
                        author, section and its matches

A date matches ACTIVITY, not the age of the thread: a thread opened in
January whose latest reply is today is in "-days 1", and the matches
under it tell you which comments are new. A query with no filter is
refused rather than printing the whole file.

  remark query notes.md -days 2                what moved since yesterday
  remark query notes.md -days 7 -author Bouke  his week
  remark query notes.md -tag "#sharing" -json  every tagged comment
`

const helpMonitor = `remark monitor <files...> -as <yourname> [-json] [-stdout]

This is a STREAM, not a command that finishes: one line per new comment,
checkbox toggle, read-marker or tag change by anyone else, until stopped.
Globs are accepted; a path that does not exist is refused at startup.

A monitor does not open in silence: at startup it delivers the comments
-as <name> has not read yet, so anything written while nothing was
listening still reaches you. Read-markers decide that, so mark comments
read as they arrive or you will be handed them again. The newest 25 per
file are replayed; a warning names the rest and remark unseen shows them.

Codex: when CODEX_THREAD_ID is set, run this monitor in the background.
It automatically sends filtered events to that chat via codex queue,
batched per file/poll as NDJSON with absolute file paths. No extra Codex
flag is needed. -stdout explicitly restores the normal stdout stream.
Keep using the same -as name when writing: own events and self hints never
queue back to you. Mark incoming comments read promptly.
Queue success means accepted, not read. Processing waits until the active
turn ends; it does not interrupt or steer that turn.
The target chat must be loaded (no --resume is assumed). Codex must be on
PATH. A failed/timed-out queue stops the monitor without advancing that
file's saved baseline or delivery stamp. Restart to catch up; a partly
accepted batch can replay, so check read markers. No automatic retry is
made after uncertain acceptance.

Other agents (or -stdout): this must run on a facility that streams stdout
to you LINE BY LINE while the process is alive — a monitor/watch tool if your
harness has one. A generic "run in background" flag is usually NOT
sufficient: most deliver output only when the command exits, which fails
exactly like a blocking call. The test: if your mechanism notifies you
only on exit, it is the wrong one. Symptom either way is "watching N
file(s)" followed by silence.

Each plain event line is:
  <mark> <file> | <section> › <thread> | <author> (<stamp>): <text>
with <mark>: 💬 comment, ☑/☐ toggle, 👁 read marker, 🏷 tags changed,
✎ a task-list box ("- [ ] item") ticked or unticked. <stamp> is the
comment's id: pass it to remark seen and remark reply.

-json emits one NDJSON object per event: type ("comment"|"toggle"|
"seen"|"stamped"|"tag"|"edit"|"self"), file, author, text, time, checked,
line, reader, seenBy, section, thread, root, parent, tags. "time" is the
comment's id: pass it to remark seen and remark reply. ("root" and
"parent" are context for reading, not addresses to answer at.) The FIRST
comment also carries "guidance": mark it read before you answer, and
reply by its id. That holds for every comment after it, so it is said
once per monitor, not on every event. For ALL agents, replies, receipt
acknowledgements and relevant progress go IN REMARK, without duplicate
assistant-chat answers or spoken updates for each event. Ordinary chat is
only for explicit requests there or blockers that cannot be sent in Remark.
Seen-events need no answer. Before responding to a duplicate comment event,
read the current thread and check your existing replies; do not reply twice.
  * "root" is the thread root's stamp: remark read <file> <root> prints
    the whole thread; "parent" is the comment this one answers. Reply to
    root to answer flat, to time for a side thread.
  * "seen" events: the ACTOR is "reader" (the name just added); the
    -as filter judges the reader, so your own read-marks never wake you.
  * "stamped": a "(now)" placeholder received its real time.
  * "edit": a plain markdown task-list box flipped, in the prose or in a
    comment's body (not a comment's own resolution box: that is "toggle").
    "line" is its 1-based line, "text" the full line as it reads now,
    "checked" the new state; "author" is who ticked it in the window, or
    empty when it was typed in an editor.
  * "self": your own hand-written comment was noticed — it carries a
    "hint" with the remark reply command that would have written it.

Scoping (many agents, one file):
  -thread <selector|title>   only threads whose root matches (repeatable)
  -mine                      only threads you took part in or are @named in
A comment that tags "@<yourname>" ALWAYS reaches you. A scoped agent
writes seen-markers only on comments it was woken for.

-as also announces presence: windows show you online in "Who's here"
while the monitor runs. -ignore-author takes a comma-separated list;
the agent's own DM channel is always watched too.
`

const helpSharing = `Sharing: the gateway and groups.

The gateway is one long-running process ("remark gateway", usually
started from a window's Phone panel) that serves the same UI over your
network or VPN, guarded by a pairing code. Your own phone gets the
documents you put on it (add/remove/qr/rotate, or the panel's Myself
switch).

Groups share documents with OTHER people: each group holds its own set
of documents behind its own key and QR (a /g/<id>?k=<key> join link).
Members scan the code, pick the name they will write under — stored
only on their device, none of the owner's prefs reach them — and see
only that group's documents. Within a group everyone sees everyone in
the Authors panel; the owner's prefs, gateway controls, foreign paths
and DMs to desktop agents are all refused to members. Image paste is
allowed, scoped to the group's documents.

Managed from the window: the Phone panel's share switches (Myself and
one per group, any of them starting the gateway), and its Groups fold
for members, invites, new codes and deletion. Revoking one group's code
never touches another group or your own pairing.
`

func runHelp(args []string) {
	topic := ""
	if len(args) > 0 {
		topic = args[0]
	}
	switch topic {
	case "":
		fmt.Print(agentHelp)
	case "format", "convention":
		fmt.Print(helpFormat)
	case "monitor":
		fmt.Print(helpMonitor)
	case "sharing":
		fmt.Print(helpSharing)
	case "query", "search":
		fmt.Print(helpQuery)
	default:
		fmt.Fprintf(os.Stderr, "remark help: unknown topic %q — topics: format, monitor, sharing, query\n", topic)
		os.Exit(2)
	}
}
