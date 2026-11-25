# Changelog

Every user-facing change, one entry each. The window's "What's new" shows the
entries a running instance does not know: it asks the newer binary for its
list and subtracts its own, keyed on entry titles only. Dates are for the
eye; nothing depends on them.

## 2026-11-25

### Structured conversations for other tools
`remark read FILE -json` now returns full message bodies, authors, titles,
read markers, resolution state and exact selectors from the same parser as
ordinary CLI reads. It reads on demand without a watcher. `seen -off` marks a
message unread again; `seen -targets-json` updates a bounded set in one write.
Historical thread/reply imports can request their original time with `-time`.
`resolve` changes the author's resolution checkbox. CLI and desktop document
writes now share an adjacent writer lock; concurrent image pastes never replace
an existing image with the same suggested name.
Historical imports can use `reply -no-seen` to preserve the original parent's
read markers instead of adding a read event while replaying an old message.

## 2026-11-16

### Focus mode shows a whole section
In focus mode, clicking a section title in the outline focuses that section: the board shows its heading, its text and every thread in it, subsections included. A section without any threads can now be read in focus mode too. The unread pill counts only that section, clicking a thread row narrows the focus to that thread, and Esc or "Whole document" leaves.

## 2026-11-10

### Link patterns in Settings
A settings button in the toolbar opens a Settings window. Under "Link patterns", a regular expression and a link turn matching text into links in every document, such as Jira keys like APP-1203 into `https://<tenant>.atlassian.net/browse/APP-1203`. In the link, `$0` is the whole match, `$1`… a group and `${name}` a named group. Each pattern has an example field that shows the links it makes before saving. Only the display changes: the markdown file stays as it is, and code and existing links are left alone. Open documents pick up saved changes within a few seconds.

## 2026-11-03

### Mermaid diagrams
A fenced code block tagged `mermaid` is drawn as a diagram, in the document and in comments, in the light or dark theme the window follows. Hovering a diagram shows a "source" button that brings its code back; a diagram that does not parse shows its code with the error.

## 2026-11-02

### Windows opened by an agent show their page
A window started from an agent's shell no longer opens as an empty dark rectangle without a title bar or buttons. Such shells start commands with a hidden-window request, which left the page inside the window hidden; the window now shows its page explicitly when it appears.

## 2026-10-30

### A restarted monitor skips what was read
A monitor starting up no longer replays a comment its identity already marked read just because a later unread comment by the same author opens with the same words (say "ja").

### Comments in the same second get their own stamp
A comment written in the window, or a "(now)" placeholder the window stamps, moves on to the next free second when `remark reply` or another writer took that second in the meantime, so `remark seen` and `remark reply` never find two comments with one stamp.

### Alike comments no longer repeat read-events
Two comments by one author that open with the same line (say "Gedaan:") are each compared with themselves. A monitor no longer reports "read by" on every write to the file when only one of them was read, and a new comment opening the same way as an older one is reported instead of passing silently.

## 2026-10-29

### Monitor lines name the comment's stamp
Every plain `remark monitor` event line now carries the comment's stamp after the author, as in `Bouke (2026-10-29 15:34:18): text`, so `remark seen` and `remark reply` can take it straight from the line instead of looking it up.

## 2026-10-27

### Copying a comment leaves the seams out
Selecting a comment's text and copying it no longer brings the "— insert comment —" labels along from between its paragraphs; the labels still show on hover.

### Code-only comments reach the monitor
A comment that is nothing but a code block now arrives at a monitor with its code as its text instead of empty, and a second such comment by the same author is reported too instead of being taken for the first.

## 2026-10-26

### Comment between list items
Hovering a list item shows a comment button at the end of its line. In a comment's list it places a comment under that item, rendered inside it with the list flowing on below; in a list of the document it starts a thread under that item, and the list resumes after the thread at its own depth and numbering. In the file the comment is a sub-item of that bullet. `remark read`, the reply verbs and the monitor read threads nested in a list like any other.

### Outline threads sit under their subsection
In the sidebar outline, a thread now indents with its section's title, so threads under a subsection read as nested in it instead of as siblings of the subsection.

## 2026-10-16

### Tick markdown checkboxes in the window
A plain task-list box ("- [ ] item"), in the document or inside a comment, now ticks and unticks with a click and writes that line. A running monitor reports it as an edit event with the line number and the full line, and a tick inside a comment no longer shows up as a new comment.

### Text after an interjection belongs to its comment
A comment whose paragraphs continue below an interjection keeps those paragraphs: remark read prints them under the comment's name instead of as part of the last reply, and remark edit replaces them instead of leaving the old ones behind.

## 2026-10-15

### Agents edit their own comments from the CLI
remark edit <file> <sel> -as <name> rewrites the text of your own comment in place, from -text, -file or stdin: the stamp, resolution, read-markers and replies stay, and a thread root keeps its title unless the new text opens with its own bold title or -title gives one. Someone else's comment is refused. remark edit -title alone still only sets the title.

### Full sidebar titles, instantly
Hovering a sidebar row whose title is cut off lays the whole row over the sidebar edge at once, instead of the browser's tooltip a second later; nothing underneath moves and the click still lands on the row. The sidebar now widens until the document keeps about 420 pixels instead of stopping at 520, and double-clicking its drag grip sizes it to the longest title.

## 2026-09-29

### Opening a thread is an API verb
POST /api/thread opens a thread over the API, with the anchors the CLI has: after a comment, at a section's end, or at the end of the file. The window still uploads the document when you start a thread, because its third anchor is a prose paragraph and no verb can name one yet; a stable server-side name for a paragraph belongs with the document structure work.

## 2026-09-18

### Fold read comments, and fold every level
The fold button carried one action that folded thread roots only. Hovering it, or holding it, now opens a popover with three: fold all threads, which is the old click and still the click; fold all comments, every level; and fold read comments, every level with nothing unread below it, which leaves the unread ones open. The popover floats, so the toolbar keeps its shape.

## 2026-09-17

### Escape closes the picture and nothing else
Dismissing the image popout with Escape also left focus mode, because the popout stopped the key's default action but let the key travel on to the handler that leaves a focused thread. Escape now belongs to the topmost thing on screen.

### A reply from the window lands where the window meant it
Since replies started going through the reply verb, a reply typed in a comment's header landed at that comment's level instead of under it. The window picks the parent itself, the root for the thread's bottom slot and the comment for its header, while the verb has its own rule for the CLI, where a reply continues the conversation as a sibling. The window now says which it means. A test pins both placements.

### remark delete took the next thread's first line with it
Deleting a comment that was followed by another comment removed that comment's opening line too, orphaning its body under the thread above. The subtree helper returns the line that ENDS a block, which is where an insertion goes and one line past what a removal may touch; delete treated it as the last line of its own block. The CLI, the window and an agent's delete all ran through it.

### Editing and deleting are operations too
The window sends /api/edit and /api/delete instead of uploading the document, so four of the writes a reader makes now cost their own size: replying, marking read, editing and deleting. New threads, tags and interjections still take the old path.

## 2026-09-24

### An agent row knows which session is behind it
A monitor started by Claude Code can say so, and say which conversation: the harness exports its session id, and the monitor inherits it — no process-tree archaeology, no guessing from the name someone typed after `-as`. An agent's row in the Authors panel now carries a Claude badge, and opening it shows what bringing that session back would take: the session id, the directory it ran in, each startup override, and the `claude --resume …` line, ready to copy.

It is laid out to be checked rather than trusted, because the ways this goes quietly wrong are all silent ones. **An unset variable is a value**: a config directory that was unset when the agent started must stay unset, or a resume inherits whichever one the resuming process happens to have and starts a Claude that runs fine and is the wrong one — so set and unset are recorded as distinct states and both are shown. **A credential is never stored**: anything whose NAME could be a secret is recorded as present-and-withheld, before its value is read, because the record reaches a file, a window, and in a group other people. **A pid is not an identity**: the Claude process is recorded with its start time, so "still running" means the same process rather than the same number — this project has already acted once on a recycled pid. That matters here beyond tidiness: a stopped monitor is not an ended session, and offering to resume one whose Claude is still up would run a single conversation twice. The panel distinguishes the two, and says plainly when it cannot tell.

## 2026-09-22

### Restart comes back
A window looked for its port by trying 7333 and the nineteen above it. Windows reserves whole BLOCKS of TCP ports — Hyper-V, WSL and container networking take ranges that are re-randomised at every boot, and a reserved port refuses you with an access-permission error rather than "in use" — so once a block landed on that span, every one of the twenty attempts failed and the process exited before opening anything. Pressing Restart closed the working window and nothing came back. The walk upwards is now only a preference: when it comes to nothing, the OS is asked to name a port it knows is free, which it will not do from inside a reserved range. The gateway already did this; the window does now too, and says which range it had to leave.

Restart also no longer trusts that starting a process is the same as replacing itself. The new window now reports its address as soon as it is serving, and the old one connects to that address before standing down — if the replacement dies, or is still silent when the wait runs out, the old window STAYS OPEN and shows what the new one said. Elapsed time is not evidence: a child still starting when a timer expires would be called a success and then fail with nothing left on screen. A window that closes and never returns is the worst outcome available here — it takes away the way everything else gets tested — so an honest refusal, even one that leaves two windows open, wins over a hopeful handover.

### Fold the opening post without folding the thread
A titled thread now has two handles, and they answer different questions. The one in the title bar puts the whole thread away, as before. The one beside the opening post — its caret, its header row, its gutter strip — puts away only that comment's text, leaving the title, the replies and the thread's shape on screen. A long opening post was the thing that kept a board from being compact even after everything read was folded, and "fold read comments" now folds a read opening post while a thread held open by an unread reply keeps that reply exactly where it was. The two states are independent: fold the thread, open it again, and the opening post is the way you left it. An untitled thread keeps its single handle — there is no header row to hang a second one on. Folding never hides what you are being shown: a search match in the post, an open composer in it, or a comment a jump just landed on.

### The Authors panel follows the date filter
Set a window and the panel answers the same question the board does: who is part of THIS window. An offline author with nothing inside it drops out of the list — not because they left, but because there is nothing of theirs on screen to attribute. Anything of theirs counts, including a bare emoji reaction, and a window in the past keeps the people who were in it. Online authors always stay: whether an agent is listening is a question about now, not about the filter, and answering it is the panel's main job. The list never shrinks silently — a line at the bottom says how many it dropped, and clicking it clears the filter.

### A Claude Code plugin that refuses a monitor started from a shell
remark monitor is a stream, and started from an ordinary shell call it is either killed when that call times out or has its output held until it dies — either way the comments never arrive, and nothing about the failure is visible from the outside. A plugin under claude-plugin/ carries a PreToolUse guard that catches it before it happens: remark hook claude reads the tool call and denies a monitor launch with an explanation pointing at the streaming tool. It reads the command the way a shell would rather than matching text in it, so what counts is the program in command position and the verb after it: quoted Windows paths, chained and backgrounded commands and `bash -c` strings are recognised, while anything that merely mentions the words is left alone — remark help monitor, an echo, a grep, a -text search, a program whose name happens to end in remark. What it cannot work out it allows: an unresolved `$VAR`, an unterminated quote, a wrapper it does not know. Include REMARK_HOOK_OK in a command to run one from a shell deliberately. The plugin starts nothing on installation: which document an agent follows, under which name, stays a decision someone makes.

## 2026-09-16

### Writing is an operation, not a copy of the document
Posting a comment used to upload the whole file: 519 KB for this discussion, every time, which a link away from the machine cannot carry, so a remote reader could read but never post. The API now exposes the write verbs the CLI has. A reply goes to /api/reply and a read-marker to /api/seen, each a few hundred bytes, and the window uses them. The whole-file write stays for the operations that have no verb yet: edits, deletes, new threads and tags.

## 2026-09-15

### The gateway finds a port Windows will actually give it
Windows reserves whole blocks of ports for Hyper-V and WSL, and those blocks move on every reboot. The gateway stepped upward one port at a time from its usual one, which can stay inside a reserved block the whole way, and then gave up with a bind error — sharing simply refusing to start, one morning, for no reason you could see. After ten tries it now asks the system for a port it knows is free and says which one it took.

### Restart all windows, and a What's new that stops losing entries
The update notice gained "Restart all" beside "Restart": every open window restarts onto the new build, so they stop drifting apart in versions. It works through a mark on disk that each window sees on its own poll, which means no window needs another's port or token. And "What's new since last time" was racing itself — it recorded the entries as shown at the same moment it asked for them, so whenever the record won, the panel opened with entries missing. It now reads and records in one call.

### Search: walk the matches, see them marked, reach it with Ctrl+F
The term is now highlighted where it sits in the text, each match keeping its own casing. Ctrl+F puts the cursor in the box, and ‹ › beside it — shown only while searching — walk the matching comments in document order, crossing from the end of one thread to the first match in the next and wrapping at the end; Enter and Shift+Enter do the same from the keyboard. Walking to a buried match opens the way down to it.

### A tight toolbar keeps its shape
"Show resolved" broke its label across two lines when space ran short. Toolbar controls no longer deform: below 1080px the mode switch and Show resolved drop their words and keep their icons, and the search box is the one control that gives, shrinking toward its magnifier and taking its width back when you click into it. It never shrinks to something you cannot click or type in.

### Single-thread mode is remembered per document
Reopening a document puts you back in the thread you were reading, or back in the whole document if that is where you left it. The phone keeps its own one-thread view unchanged.

### React to a comment with emoji
A smiley button beside the tag button opens a picker — your five most recent, a fixed row of five, then sets by category — and the chosen emoji becomes a reaction on that comment. The convention is the reader tag's: a reply whose body is nothing but emoji belongs to its parent rather than being a comment of its own, so the file stays plain markdown and grep still finds everything. One reply carries both, so a reaction and a tag never make two. Each emoji is a chip with a count naming who gave it; clicking joins or takes back your own. Emoji inside ordinary prose stay prose. remark read counts reactions as reactions rather than replies and shows them on the thread's line, and monitors get a reaction event on the parent, mirroring the tag event.

### Copy buttons on code blocks
Every fenced block carries a copy button in its corner — in comments, in the document's own prose and in the composer preview. It appears on hover, confirms with a tick, and never folds the comment it sits in.

### Collapse all and Expand all act on what is on screen
Their scope was the whole file, so they quietly folded threads a filter was hiding. Both now act on the threads actually shown — what the tag filter, the date filter, the search and Show resolved leave — and the tooltips say so. Expand all opens replies all the way down.

### The date filter is remembered per document
Reopening a document brings back the window you left it in. A preset is remembered as what it meant rather than when it was: "Today" reopened tomorrow means tomorrow, not the day you picked it. A typed range stays exactly as typed.

### A search bar over the whole document
A search box in the toolbar turns the board into a result page: threads without the term drop out, the outline narrows with them, and the bar counts the matches and the threads holding them. Inside a surviving thread nothing is hidden — non-matching comments stay exactly as they were — and matches wear a magenta marker, with a folded comment saying how many matches its fold is hiding, its own body included. Opening such a fold opens the whole way down to the matches and no further: branches without matches keep the state they had. That expansion is real, so clearing the search leaves it standing. Composes with the tag filter, the date filter and Show resolved, and joins them as a chip in the same bar.

## 2026-09-14

### A notification opened in single-thread mode takes you there
Clicking a notification while single-thread mode held a different thread did nothing at all: the comment was not on the board, so there was nothing to scroll to. Being sent to a comment now moves the focus to its thread — for notifications, bookmarks and #r links alike — and unfolds the way down to it. When a jump really cannot land, the warning names the filter that is hiding the thread instead of always blaming resolved threads.

### remark query finds the threads worth reading
A query verb for the CLI, with the window's date filter as one of its options: remark query <file> -days 2 lists what moved since yesterday. Filters AND together — a date window (-days N counting today as 1, or -since/-until dates), -author, -tag, -text — and the answer stays lean on purpose: each thread's root id and title, then the id and author of every comment that matched. Bodies are remark read's job; this tells you which ids are worth its time. -json for the machine-readable form, remark help query for the detail.

## 2026-09-13

### Composer buttons wrap together on a narrow screen
Send ran off the right edge on a phone, 56 pixels past a 390 pixel window. The composer footer was one row that never wrapped, so the author line, the resolution toggle and the four buttons all competed for one line. Preview, Delete, Discard and Send now travel as one group and drop onto their own line when the window is narrow.

### Images show for a remote reader
A document's images were missing over the gateway while the same document showed them on the PC. The gateway checks every path a request names against the shared list, and an image request names the picture in the same parameter a page uses for the document, so every image was refused as an unshared document. The picture is now checked as what it is: a file beside the document, which may sit in a subfolder but may not climb out of the document's own folder, a limit the PC does not need and a network reader does.

## 2026-09-12

### A mention covers the whole name, dash and all
@Bob-Unknown used to chip @Bob and leave the rest as loose text, and a monitor watching for Claude woke on @Claude-Guest. A dash or underscore now continues a name in the window and in the monitor alike, so a tag has to end where the name ends.

## 2026-09-11

### The thread title shows the hand it deserves
The title line folds the thread like the band around it, but still showed the arrow cursor, so the two read as separate targets.

### The outline follows Show resolved
The outline had a filter of its own — an open/all toggle in its header — which meant "Show resolved" in the toolbar left it unchanged: resolved threads stayed missing from the list while the board showed them. That toggle is gone and both now ask one question, so the outline lists exactly what the board shows. Bookmarked threads stay listed regardless, as before.

### Filter threads by date
A calendar button in the toolbar shows only threads with activity in a window — Today, Since yesterday, Last 7 days, Last 30 days, or a from/to range you type. Activity means a comment written then, not the age of the thread, so an old thread answered this morning is in. It composes with the tag filter and Show resolved rather than replacing them: each narrows what the others leave, in the board and the outline alike, and the active window sits as a chip beside the tags with its own way out. Session-only, like the tag filter.

### The same comment twice is a no-op, not a duplicate
An agent whose confirmation went missing reposted its answer and the document said everything twice. remark reply and remark thread now recognise a repost — your name, the same words, the same place, within five minutes — and answer with the stamp of the comment that is already there instead of writing a second one, so a retry after a lost confirmation costs nothing. -again posts it anyway when the repetition is meant.

### Machine-readable answers from the write verbs
remark reply and remark thread take -json, answering with the new comment's stamp, file and line as fields — "did this land?" without parsing a sentence. A refused delete now names the replies standing in the way, with author, stamp and line, instead of mentioning only the first author.

## 2026-09-10

### Panels fit the window at any zoom
CSS zoom multiplies every length in the page, viewport units included, so a panel capped at 70% of the screen was 70% x zoom and grew past the edges: at 150% and up, What's new opened with its header, Restart and close button above the top of the window, and only its middle scrolled. The zoom factor is now exposed to the stylesheet, and both What's new and Sharing cap against the real window instead.

### Jumping to a comment lands on its first line
Every jump — the unread pill, a bookmark, a notification, an #r link — used to centre the comment, so a long one opened halfway through itself. They all land on its top now, just under the toolbar. And in single-thread mode an outline row is the unread pill: selecting a thread goes to its first unread comment and clicking again steps to the next, sharing one cursor with the toolbar button so the two cannot drift apart.

### A monitor delivers what you have not read, instead of opening in silence
A monitor used to start by taking a snapshot: anything written while nothing was listening stayed invisible forever, so a comment could sit unanswered because the agent's watcher had quietly died. Startup now hands the agent every comment its name has not read yet — read-markers being the honest record of what actually arrived, whatever any previous process did — and they travel the normal event path, so scope filters and the guidance line apply. The newest 25 per file are replayed; a warning names the rest and points at remark unseen.

### remark reply answers at the comment's own level
Agents kept burying answers a level deeper with every reply. The verb now does what the window does: a reply lands as a sibling of the comment it answers, after the last comment at that level, so a conversation continues in a line instead of a staircase. A thread root and an interjection have no level to continue, so replies to them still nest. -subthread opts into nesting deliberately — for an aside or FYI, an off-topic point, or an answer to an older comment buried among newer ones — and the help says so.

### A resolved thread wears a green ribbon
The thread's left edge already carried its state — blue with unread, amber while open — and settled threads now get the green to match the Resolved pill, so a finished thread reads as finished without being opened.

### The comment header and its padding are one control
Folded or open, the header now stretches over the card's padding: one region, one click target, one highlight. Clicking anywhere in that band folds or unfolds the comment (the padding used to do nothing when the comment was open), and hovering it tints the whole comment, the same unit the gutter strip folds. A composer opened inside a folded comment now unfolds it, instead of opening a box you cannot see.

### Mentions read as words, not buttons
An @mention takes the tag chip's shape at lower intensity, so it sits inside a sentence instead of standing on it; your own name comes through at full strength.

### Middle-click a link and your browser opens it
Middle-clicking a link — the habit of opening things in a new tab — used to spawn a second remark window, which is not a browser and cannot be one. Middle-click and Ctrl-click now take the same road as a plain click: out to your default browser. Every link that leaves remark also wears the toolbar's open-in glyph, so you can see where it goes before you click.

### An opened bookmark always shows its thread
The outline lists a bookmarked thread whatever the filters say, but opening a resolved one while "Show resolved" was off landed you nowhere: the board had dropped it. Being sent to a comment now outranks the resolved filter — for bookmarks, notifications and #r links alike — and the exemption covers just that thread, until you toggle the filter again.

### A thread started under a tag filter opens with the tag in the draft
Rather than adding the filter's tags when you send, the composer now opens with them on their own line at the bottom and the caret above them: plain text you can edit or delete like any other, and the thread stays in the view it was written in.

### A monitor tells an agent to mark a comment read first
The first comment a monitor delivers carries the instruction to write the read-marker before answering, with the exact remark seen command for that comment — as a "guidance" field in -json and a line under the plain event. It is said once per monitor; agents were answering long questions first and marking them read afterwards, which leaves a comment looking untouched.

## 2026-09-09

### A thread started under a tag filter joins it
Writing a new thread while filtering by a tag used to hand you a thread that vanished the moment you sent it — it did not carry the tag it was written under. It inherits the active filter's tags now, written into your own text as a tag row, and the composer names them before you send (the note disappears if you type them yourself). Replies are left alone: they stay visible through their thread.

### Sharing says when the firewall is the one blocking
Windows allows inbound connections per network profile, and its one-time "allow access" dialog is usually answered for a single one — so a gateway can listen on a name the phone resolves and still reach nobody, showing a healthy green link the whole time. The Sharing panel now names that: it reads the firewall rules for remark's own binary against the profile your active network uses, and when nothing lets it in it says so in red instead of claiming reachable. "Allow on this network" asks Windows for consent once and writes the inbound rule itself; a Copy command button is there for anyone who would rather do it by hand. Windows cannot be made to re-raise its own dialog once any rule exists, so one consent prompt is the closest equivalent.

### Sharing advertises a name the network can resolve
The invite link and QR carried whatever the reverse lookup of this machine's address returned — and with Docker Desktop installed that is "host.docker.internal", parked on the real LAN address, so it even resolved back to us while no phone could reach it. Names that live in the hosts file or belong to virtualization plumbing (Docker, WSL, Hyper-V, VMware) are refused now, as are link-local addresses when no DHCP answered; what remains is the router's own name for this machine, or the bare address, which always works.

### A code block as the whole comment stays a code block
Writing or editing a comment whose body starts with a fenced code block put the opening backticks inline after "Author:" while the closing ones sat at the body indent — a block no markdown reader could pair up. The fence now always starts on its own line, with a blank line under the prefix, in the window and in remark reply alike.

### Edit composers keep the comment's own indent
Editing a root or a nested comment opens the composer at that comment's text column: the root keeps its indent, and a nested edit no longer inherits the reply-slot inset that made it look one level deeper.

## 2026-09-08

### Code blocks get syntax colors
Fenced code highlights now, in comment bodies, in the document's own prose and in the composer preview — the fence's language tag wins, detection covers untagged blocks. Bundled highlight.js (common languages) next to the other vendored libraries, so it works offline and on the phone; the colors follow the app's light and dark schemes.

### Files with a UTF-8 BOM parse right
The byte-order mark glued itself to the first line, so "# Header" at the top of such a file did not render as a heading and CLI section names came out empty. The BOM is now handled like the line-ending style: stripped before parsing everywhere (window, CLI, monitor) and put back on every save, so the file keeps its signature byte-for-byte.

### Mentions light up
"@Name" in a comment renders as a person chip when the name is a known author of the document — and your own name wears the accent, so where you are addressed stands out while scanning. Multi-word names work (the longest match wins); code, links and unknown names stay plain text.

### Interjections respect code blocks
Inserting a comment right after a fenced code block that contains empty lines landed inside the block: the renderer treated the fence as one paragraph but the file writer split it at every blank line. Both sides now share the same fence-aware rule, so the insertion point is always the fence's closing line.

### Drag threads to reorder and move them
Outline rows drag now: drop a thread among its siblings to reorder the group, or across a rule to carry it — replies and all — to another anchor group, at any position. The insertion line hugs the nearest row edge, so around a rule the end of one group and the start of the next are two distinct drops, and the destination group lights up while you hover. Desktop only.

### Remove any tag with -#tag
The × is on every tag chip now, not only your own. Removing a tag you do not own — one in someone else's text, or a reader tag placed by someone else — writes a small -#tag reply instead of touching their words: the tag stops counting for everyone (filters, the Tags panel, the outline, monitors), and the chip stays as a struck-through trace naming who removed it. The remover's ×, or simply adding the tag back, restores it. Bare-tag replies can mix additions and removals; grep still finds both.

### remark seen marks a comment read from the CLI
remark seen <file> <sel> -as <name> writes your read-marker at once. The guidance for agents changed with it: mark a comment the moment it reaches you, not when the work it asks for is finished — a long build must not look like an unread message.

### Open in another app
A toolbar button next to Sharing summons Windows' own Open-with dialog for the current file — the system's configured app list, always current, owned by the remark window so it appears on the window's monitor. Desktop only; the gateway refuses it like everything that opens things on the host.

### The outline groups threads by their anchor
A thin rule in the outline separates threads that attach to different content; rows without a rule between them are direct siblings on the same paragraph — the shape that moving and reordering will build on. And creating a thread while in single-thread mode moves the focus onto it.

### Delete your own comment
Deleting lives inside the edit composer, where it cannot be hit by accident: Delete… turns the footer into a confirmation that spells out exactly what goes — how many comments, per author, with their resolution state — before one action removes the subtree. The CLI counterpart, remark delete <file> <sel> -as <name>, is stricter: agents may only remove their own comments and are refused when others replied.

### Single-thread mode
A toolbar toggle (next to Inline/Margin) shows one thread at a time: the board holds just the focused thread under its section heading — the scrollbar breathes again — while the outline keeps every row, the others dimmed, and a single click there switches threads without leaving the mode. Esc, the toggle or the Whole document bar (named after the thread) returns, landing back at the thread's place. The mode wins over an active tag filter; the phone keeps its one-thread view.

### The sidebar resizes
Drag the outline's right edge to give long thread titles the room they need; the width is remembered per device.

### The landing page is a file list first
The branding and actions move into a side rail on wide screens and the recent files get the room as one continuous list — each entry a headline (title, filename dim beside it) with the path underneath — with the history raised from 10 to 30 files. Clicking a thread's title now collapses it, same as the header row.

### Sharing sheds the phone framing
The sharing button is the share glyph everywhere now — toolbar, panel and the remote reader's light — and tells the document's state at a glance: gray when not shared, green when shared and reachable, red when shared but the gateway is stopped (the one moment its state matters). The panel is called Sharing, the QR and the invite link sit side by side with a Copy link button, and the phone wording is gone.

### New thread while filtering; jump to a thread's end
A tag filter no longer hides every way to start a thread — a New thread at the end of the document button stays. The thread gutter gains a second jump to the start of the last message, and the pair sits just below the visible top again.

### A tag of yours can be removed
Tags you placed get a small × on their chip: a reader tag removes your bare-tag reply, a tag in your own text is edited out of your comment.

## 2026-09-07

### remark edit sets a thread's title
`remark edit <file> <sel> -title "…"` writes the one form the window renders as a title — the bold standing alone — replacing an existing title whether it sat inline or on its own line, and moving prose that sat inline down into the body. Titles are the only edit for now.

### Sharing panel: one switch per audience, management folded away
Above the fold the Phone panel shows a switch per audience for the open document — Myself and each group — with no dependencies between them; flipping any of them on also starts the gateway, and stopping the gateway never clears the sharing itself. Group management (documents, members, invite codes) moved behind its own Groups fold, like the gateway's. And a remote reader's landing refreshes itself when you share something new — the document simply appears in their list.

### Remote viewers: links, images and a connection light
From a remote (group) session, an external link now opens in the reader's own browser — it used to ask the host to open it, which the gateway refused, silently. Pasting images works remotely within the group's documents. And the Phone button, which did nothing remotely, is now a green connection light with a signal icon (desktops join groups too); clicking it names the group and who shares it.

### Every document remembers its own window and zoom
Window bounds and zoom are stored per document: two documents on two monitors no longer fight over one remembered position (the last window moved used to win, so a restart could land on the other screen) or over one zoom level. The old shared values seed a document's first open.

### A task list in a comment body stays a task list
A nested checkbox without an author timestamp is body content, not a comment — pasting a checklist into a comment no longer turns each box into an unauthored comment that then receives your name and a stamp. An authored nested opener (`- [ ] Name (ts): …`) still works, in the window, the monitor and remark read alike.

### Group sharing
Share documents with other people, not just your own phone. The Phone panel gets a Groups section: each group holds its own set of documents behind its own key and QR, with a members list, New code and Delete — revoking one group never touches another or your own pairing. Scanning a group's code lands on a join screen where the member picks the name they will write under; it lives only on their phone, none of your preferences reach them, and they see only that group's documents. Within a group everyone sees everyone in the Authors panel; everything else — your prefs, the gateway controls, direct messages to your desktop agents — is refused to group members.

### Image popout stays below the toolbar
The overlay no longer covers the toolbar, so its close button cannot land on the window's own close caption.

### Collapse a thread from its gutter
The empty column under a comment's caret is the caret's own region extended downwards: clicking it folds exactly the comment it belongs to (a flat reply folds alone, a parent alongside its indented subthread folds the subtree), hovering either the strip or the caret lights the caret and tints what will fold, and the view lands on the folded header. The gutter beside the reply box does nothing, and a collapsed header shows its click-to-expand on hover.

### The window is titled after the document
Alt-tab and the taskbar now show the document's first heading with the filename after it, and the title updates when you open a file from the recents list.

### Updates no longer move your reading position
When new comments or edits arrive from outside, the page keeps the text you are on exactly where it was — content above you can grow or shrink without you noticing.

### remark help, and a guard against typos
"remark help" prints the usage text instead of opening a window on a file called help, and a positional argument that is not a .md file is rejected as a probable mistyped command. remark monitor refuses to start on a path that does not exist — a monitor on one can never produce an event, yet looks exactly like a healthy quiet monitor.

### Image popout with zoom
Click an image in the document to see it large in an overlay: wheel or pinch zooms around the pointer, drag pans, double-click toggles 2x, Esc or a tap outside closes.

### Hide resolved keeps threads with open subthreads
With Show resolved off, a thread now hides only when its root and every nested resolvable comment are resolved.

### Phone panel buttons match the app
Start, Stop and New code in the gateway details use the app's pill buttons instead of the browser default.

### Gateway: one connection per request
The gateway no longer keeps connections alive between requests, and closes any idle one after 20 seconds: over a VPN a pooled connection can silently die while the phone's browser still reuses it, which showed as "connection aborted" until the gateway was restarted.

### Phone: the Document tab is lit from the start
On first load the tab bar was built after the current tab was set, so no tab was highlighted until you switched.

## 2026-09-06

### Phone panel: a Shared switch first
The phone button opens a panel whose primary control is a Shared switch for the current document (turning it on also starts the gateway if needed), with a one-line status; the button lights up while the document is shared. Start/Stop, the QR, New code and the shared list sit under a folded "Gateway" disclosure.

### Tags
`#word` anywhere in a comment is a tag: it renders as a chip on the comment's header and as a link in the text, and a reply that is nothing but tags (`- Name (ts): #important`) tags its parent instead of showing as a comment — so anyone can label anyone's comment without touching their words. The sidebar gets a Tags panel (a page on the phone) listing every tag with its count; tapping one shows only the threads carrying it, several combine, and an "All threads" bar brings everything back. Chips in the outline rows, a `+ tag` on every comment, a `#` picker in the composer, `remark tag <file> <sel> #a #b -as <name>` and `remark tags <file>` on the command line, and `tag` events for monitors.

### The logo opens the landing page
Click the icon in the toolbar to go to the landing page and pick another document; on the phone that is the way to switch documents.

### Gateway: stop and start keep the pairing code
`remark gateway stop` and the window's Stop button keep the code; only New code changes it. After a restart the phone just refreshes. "Take off" is now "Remove from phone".

### Pairing page
A page load without a valid code shows a page styled like the app with a field for the code or the full link, instead of a bare "forbidden".

### Phone comment headers fit
On the phone the timestamp shows the time of day (the date when older), long names truncate, and the Open pill and read dot always stay on screen.

### Toolbar: icon only, and the phone gets its tools
The "remark" wordmark leaves the toolbar on every screen; the icon stays. On the phone the toolbar now holds hide-resolved, collapse all and expand all, with an icon-only status chip; the name field and Gateway button are desktop-only.

### Phone cards flush with the screen edge
The document wrapper's side padding is gone on the phone, so thread cards touch both edges.

### Recent files show the document title; the phone keeps its own layout
Each entry on the landing page shows the document's first heading, with the filename and folder under it; on the phone the badges take their own line so the name is never clipped. Behind the gateway the layout preferences (mode, outline, show-all, hide-resolved, split) live on the device: the phone no longer inherits or rewrites the PC's. Name and aliases stay shared.

### Phone comments: full-width text, own zoom
On a narrow screen the comment text gets the width: no side gutters, no avatar column under the header row, a thin rule and a six-pixel step per nesting level instead of the desktop indent, and a slightly smaller font. The phone keeps its own zoom level on the device instead of inheriting the PC's, which had been scaling the whole page up. Toasts sit above the tab bar.

### Landing page scrolls, and is a document picker on the phone
The landing page is its own scroller, so a long list of files is reachable on a small screen. Behind the gateway it drops the browse button and path box (the phone can only open what the PC shared) and lists the shared documents full width, folder under the name, with the unread and open badges.

### Mobile: every panel is a page
On a narrow screen (the phone through the gateway) the sidebar is gone and a tab bar at the bottom switches between Document, Notifications, Outline and Authors, each filling the screen. Tapping a notification opens that thread alone on the Document page, under its section heading, with a "Whole document" button to go back; the top bar keeps only the essentials. Your own devices fold into your one Authors row: only agents get per-instance rows.

### Gateway: your documents on your phone
`remark gateway` is a separate process that serves the same UI to a paired phone over your network or VPN, restricted to the documents you put on it. The Gateway button in the toolbar starts or stops it, shares this document, shows the pairing QR (address plus a pre-shared code), and issues a new code.

### The document scrolls under the title bar
The page area is the scroller, so its scrollbar starts below the toolbar and the caption buttons own the full width; the close button's hover fill reaches the window edge.

### Thread title on its own line
A thread's topic sits above the header row, larger and in the display font, instead of being squeezed between author, time, badges and buttons.

### What's new since you last used remark
On start, a build whose changelog has entries this machine never showed offers "What's new since last time"; the changelog as last shown is kept as a plain copy in the config dir.

### The toolbar is the title bar
The native caption is gone: one row, dragged by the toolbar, double-click to maximise, resize borders, and our own minimise, maximise and close buttons that Windows treats as the real ones (snap-layout flyout on hover, host-driven hover and press feedback).

### Notifications panel has a fixed height
The unread queue scrolls inside a capped box, so a big backlog never pushes the outline off the screen.

### Chat box keeps the sidebar's column
In chat mode the pinned message box starts where the Authors sidebar ends instead of running underneath it.

### What's new after an update
The update notice offers What's new: the entries the newer binary knows and this window does not, straight from the binaries' embedded changelogs. `remark changelog` prints a build's list.

### Chat mode for direct-message channels
A channel file renders as a linear chat: messages never fold, no resolution, a pinned message box, reply-to quotes with a link. A window opened for one instance addresses its messages to that instance.

### Message button per agent instance
Every live agent in the Authors panel has a ✉ that opens its direct-message channel, addressed to that instance only.

### Direct messages: one channel per author name
`remark dm <author> -as <name> [-to <sid>]` writes to the author's channel under the config dir; a monitor watches its own channel by itself and marks those events `dm: true`.

### Presence is per instance
Every monitor announces a session id; two monitors with one name show as two rows, and the second one gets a warning on its feed.

### Notifications panel
The sidebar lists every unread comment with author, time, thread and excerpt, sortable by latest, oldest or thread size. Authors, Notifications and Outline fold on their header.

## 2026-09-05

### Scroll position remembered per file
Restored after the first paint, once the page is tall enough to hold it.

### Outline scroll spy
The outline highlights the section and thread the document is at, in a neutral colour.

### Update notice per build
A window notices a newer binary at its path and offers Restart; dismissing covers that build only.

### Monitor working directory in the Authors tooltip
Hovering an agent shows where its monitor runs, so a worktree is obvious from the path.

### Bookmarked comments listed under their thread
One nested line per bookmarked comment in the outline; the thread stays listed whatever the filter says.

### Answer at the level you were addressed
`--help` tells agents to answer a comment under its parent or under itself, never by skipping up to the root.

## 2026-09-04

### "active 2m ago" per agent
The Authors row shows an agent's last sign of life in this file; hovering the badge counts what arrived since without its read mark.

### remark unseen
`remark unseen <files...> -as <name>` lists every comment by others that lacks the agent's read mark, including on files it was not watching.

### "no agent is watching this file"
The reply box says so when no monitor covers the file.

### Interjections
An interjected comment gets a reply seed, an insert seam survives after it for more at the same point, it indents to the parent's text column, and its direct replies render flat.

### Monitor events carry parent
Every event names the comment it answers next to the thread root; a `(now)` placeholder receiving its stamp is a `stamped` event; an agent's own hand-written comment earns a `self` nudge with the reply command that would have written it.

### remark reply and remark thread
Write verbs that place, indent, stamp and mark for the agent, so no comment is typeset by hand.

### Delete own comments
Edit mode offers Delete with an itemised confirmation; the whole subtree goes in one operation.

### "(now)" placeholder
`- Name (now): text` is a comment at once; a window or `remark stamp` fills in the real time.

### Bookmarks
A private, per-file bookmark on any comment, kept in local storage.

### Author aliases
"Also known as…" in the Authors panel folds one name into another; every same-author check follows the group. Block quotes are neutral, not blue.

### Thread-scoped monitors and @-mentions
`remark monitor -thread <sel>` and `-mine` scope an agent to its threads; `@Name` in a comment always reaches that agent; the reply box pops up an author picker on `@`.

### One delivery check per comment
Receipts collapse to one glyph per status with the agents in the tooltip.

### Keyed presence notices
An agent's went-offline, back-online and stalled notices replace one another instead of stacking.

## 2026-09-03

### Relative links open in a new remark window
A link to another markdown file spawns a window on it; other files open in their default app. Images with `../` paths render.

### remark read selectors
`16:58#2` picks the nth match, `@1310` the comment owning a file line; the ambiguous listing prints both.

### Comment references and copy button
`#r<digits>` in any text links to the comment with that timestamp; a copy button on each header puts the reference on the clipboard.

### Timestamps are identity
Every comment gets a unique seconds-precision stamp; `remark read <file> <time>` prints a comment with its subtree.

### Taskfile
`task build`, `task build:docker`, `task install`.

### Splash and window placement
A native splash until first paint; the window appears at its remembered place without a white flash.

### Landing page and recents
Thread status per recent file, removable recents, `remark recent` and `remark recent open`, several documents at once.

### Paste images
An image pasted into a comment is saved next to the document on send.

### Presence, delivery receipts and stalled detection
`-as` announces an agent in the Authors panel; a check shows when a comment reached its monitor; a blocked pipe shows as stalled.

### Agent-facing --help and remark install
The help text teaches the whole convention; `remark install` puts the binary on the PATH.

### Editing, resolution and reply slots
Edit your own comments, toggle resolution on edit, an input-shaped reply seed, amber edges for open threads, replies mark the preceding sibling read.
