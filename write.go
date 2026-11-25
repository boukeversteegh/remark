package main

// remark reply / remark thread: the write verbs. An agent that writes a
// comment by hand has to count an indent, place the item after the parent's
// whole body and keep every paragraph, fence and table line at the body
// indent — and gets one of those wrong often enough (the discussion file
// records three such faults in one evening). Here the tool typesets it.
//
//	remark reply  <file> <selector> -as <name> [-text t | -file p | stdin]
//	remark thread <file> -as <name> [-title t] [-plain]
//	              (-after <selector> | -section <heading> | -end) [-text|-file|stdin]
//
// The selector is what `remark read` accepts ("14:05:31", "16:58#2", "@1310").
// The new comment is stamped with a real, unique time and, for a reply, the
// agent's name is added to the parent's seen-marker — replying is the honest
// proof of having read it. The file is re-read right before writing and the
// write is retried if it changed underneath.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	writeSeenRe  = regexp.MustCompile(`<!--\s*seen:\s*([^>]*?)\s*-->`)
	writeFenceRe = regexp.MustCompile("^\\s*(```|~~~)")
	// a body whose first line cannot sit inline after the author prefix
	// ("#word" is a tag, not a heading: it may stay inline)
	writeBlockyRe = regexp.MustCompile("^(```|~~~|\\||#(\\s|$)|>|[-*+] |\\d+[.)] |!\\[)")
)

type writeArgs struct {
	file, sel, as, text, textFile, title, after, section, to string
	end, plain, stdin, subthread, again, asJSON, opener      bool
	// keepTitle: a body edit on a thread root keeps the root's title unless
	// the new text brings its own (the CLI; the window sends the whole text)
	keepTitle            bool
	requestedTime        string
	seenOff, targetsJSON bool
	literalBody          bool
	noSeen               bool
}

// writeRecentDuplicate finds a comment by `as` among candidates carrying the
// same text, written recently — the fingerprint of a retry after a lost
// confirmation rather than a second thought. A caller that never saw the
// first answer would otherwise post the same words again, which is exactly
// how a document ends up saying everything twice.
func writeRecentDuplicate(lines []string, candidates []*readNode, as, body string, within time.Duration, now time.Time) *readNode {
	want := monNormalize(body)
	if want == "" {
		return nil
	}
	for _, c := range candidates {
		if c.author != as || monNormalize(readNodeBody(lines, c)) != want {
			continue
		}
		// an unparseable or absent stamp ("(now)") still counts: same author,
		// same words, same place is signal enough
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", c.time, time.Local); err == nil {
			if d := now.Sub(t); d > within || d < -within {
				continue
			}
		} else if t, err := time.ParseInLocation("2006-01-02 15:04", c.time, time.Local); err == nil {
			if d := now.Sub(t); d > within || d < -within {
				continue
			}
		}
		return c
	}
	return nil
}

// writeDupWindow is how far back an identical comment counts as the same one.
const writeDupWindow = 5 * time.Minute

// writeJSONOut prints one machine-readable line, so a caller can answer "did
// this land?" from a field instead of parsing a sentence.
func writeJSONOut(v map[string]any) {
	b, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark:", err)
		os.Exit(1)
	}
	fmt.Println(string(b))
}

func writeParseArgs(args []string) writeArgs {
	var a writeArgs
	var pos []string
	for i := 0; i < len(args); i++ {
		s := args[i]
		if !strings.HasPrefix(s, "-") {
			pos = append(pos, s)
			continue
		}
		key := strings.TrimLeft(s, "-")
		val := ""
		if j := strings.Index(key, "="); j >= 0 {
			key, val = key[:j], key[j+1:]
		} else if key != "end" && key != "plain" && key != "stdin" && key != "subthread" &&
			key != "again" && key != "json" && key != "opener" && key != "off" && key != "targets-json" && key != "literal-body" && key != "no-seen" && i+1 < len(args) {
			i++
			val = args[i]
		}
		switch key {
		case "as":
			a.as = val
		case "time":
			a.requestedTime = val
		case "literal-body":
			a.literalBody = true
		case "no-seen":
			a.noSeen = true
		case "off":
			a.seenOff = true
		case "targets-json":
			a.targetsJSON = true
		case "text":
			a.text = val
		case "file":
			a.textFile = val
		case "title":
			a.title = val
		case "after":
			a.after = val
		case "section":
			a.section = val
		case "to":
			a.to = val
		case "end":
			a.end = true
		case "plain":
			a.plain = true
		case "stdin":
			a.stdin = true
		case "subthread":
			a.subthread = true
		case "again":
			a.again = true
		case "opener":
			a.opener = true
		case "json":
			a.asJSON = true
		default:
			fmt.Fprintf(os.Stderr, "remark: unknown flag -%s\n", key)
			os.Exit(2)
		}
	}
	if len(pos) > 0 {
		a.file = pos[0]
	}
	if len(pos) > 1 {
		a.sel = pos[1]
	}
	return a
}

// writeBody returns the comment text from -text, -file or stdin.
func writeBody(a writeArgs) string {
	switch {
	case a.text != "":
		return a.text
	case a.textFile != "":
		b, err := os.ReadFile(a.textFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "remark:", err)
			os.Exit(1)
		}
		return string(b)
	default:
		b, _ := io.ReadAll(os.Stdin)
		return string(b)
	}
}

// writeUniqueStamp picks the current second, bumping forward past stamps
// already present in the file.
func writeUniqueStamp(content string, now time.Time) string {
	taken := map[string]bool{}
	for _, m := range stampTakenRe.FindAllStringSubmatch(content, -1) {
		taken[m[1]] = true
	}
	t := now
	for taken[t.Format("2006-01-02 15:04:05")] {
		t = t.Add(time.Second)
	}
	return t.Format("2006-01-02 15:04:05")
}

// writeItemLines typesets one comment: the item line at indent, every body
// line re-indented to indent+2 (fences and tables included, verbatim inside).
func writeItemLines(indent int, checkbox bool, author, ts, title, body string) []string {
	return writeItemLinesMode(indent, checkbox, author, ts, title, body, false)
}

func writeItemLinesMode(indent int, checkbox bool, author, ts, title, body string, literal bool) []string {
	pad := strings.Repeat(" ", indent)
	bodyPad := pad + "  "
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if !literal {
		body = strings.TrimRight(body, " \t\n")
	}
	bodyLines := strings.Split(body, "\n")
	if body == "" {
		bodyLines = nil
	}
	bullet := "- "
	if checkbox {
		bullet = "- [ ] "
	}
	head := pad + bullet + author + " (" + ts + "):"
	var out []string
	inline := ""
	if title != "" {
		inline = "**" + strings.TrimSpace(strings.ReplaceAll(title, "**", "")) + "**"
	} else if len(bodyLines) > 0 && strings.TrimSpace(bodyLines[0]) != "" && !writeBlockyRe.MatchString(strings.TrimSpace(bodyLines[0])) {
		inline = strings.TrimSpace(bodyLines[0])
		if literal {
			inline = bodyLines[0]
		}
		bodyLines = bodyLines[1:]
	}
	if inline != "" {
		head += " " + inline
	}
	if checkbox && indent == 0 {
		head += " <!--thread-->"
	}
	out = append(out, head)
	// a body that opens with a fence gets a blank line under the prefix, so
	// the block stands on its own in every markdown reader
	if len(bodyLines) > 0 && writeFenceRe.MatchString(strings.TrimSpace(bodyLines[0])) {
		out = append(out, "")
	}
	// strip the common leading whitespace of the body, then re-indent
	minLead := -1
	inFence := false
	for _, l := range bodyLines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		lead := len(l) - len(strings.TrimLeft(l, " \t"))
		if minLead < 0 || lead < minLead {
			minLead = lead
		}
	}
	if minLead < 0 {
		minLead = 0
	}
	if literal {
		minLead = 0
	}
	for _, l := range bodyLines {
		if strings.TrimSpace(l) == "" {
			if literal {
				out = append(out, bodyPad+l)
			} else {
				out = append(out, "")
			}
			continue
		}
		if len(l) >= minLead {
			l = l[minLead:]
		}
		if writeFenceRe.MatchString(l) {
			inFence = !inFence
		}
		out = append(out, bodyPad+l)
	}
	_ = inFence
	return out
}

// writeAddSeen appends name to the seen-marker on line (creating one).
func writeAddSeen(line, name string) string {
	if name == "" {
		return line
	}
	if m := writeSeenRe.FindStringSubmatch(line); m != nil {
		for _, n := range strings.Split(m[1], ",") {
			if strings.TrimSpace(n) == name {
				return line
			}
		}
		names := strings.TrimSpace(m[1])
		if names != "" {
			names += ","
		}
		return strings.Replace(line, m[0], "<!--seen:"+names+name+"-->", 1)
	}
	return line + " <!--seen:" + name + "-->"
}

// writeInsert splices item lines into content at line index at (after
// trimming blank lines above it so exactly one blank separates), preserving
// the file's line ending.
func writeInsert(content string, at int, item []string) string {
	eol := "\n"
	if strings.Contains(content, "\r\n") {
		eol = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if at > len(lines) {
		at = len(lines)
	}
	for at > 0 && strings.TrimSpace(lines[at-1]) == "" {
		at--
	}
	block := append([]string{""}, item...)
	if at >= len(lines) || strings.TrimSpace(lines[at]) != "" {
		block = append(block, "")
	}
	out := append([]string{}, lines[:at]...)
	out = append(out, block...)
	out = append(out, lines[at:]...)
	// a file that ended without a newline keeps ending with one now
	s := strings.Join(out, eol)
	if !strings.HasSuffix(s, eol) {
		s += eol
	}
	return s
}

// writeLogNote records a tool-written comment so the writer's own monitor
// does not mistake it for a hand edit and nudge about it.
func writeLogNote(file, stamp string) {
	abs, _ := filepath.Abs(file)
	p := monWritesLog()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, strings.ToLower(abs)+"|"+stamp)
		f.Close()
	}
}

// writeWithRetry runs compute on the file's current content and writes the
// result unless the file changed meanwhile, in which case it recomputes.
func writeWithRetryErr(file string, compute func(content string) (string, error)) error {
	lock, err := acquireDocumentLock(file, 10*time.Second)
	if err != nil {
		return err
	}
	defer lock.release()
	file = lock.target
	for attempt := 0; attempt < 3; attempt++ {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		out, err := compute(string(b))
		if err != nil {
			return err
		}
		// readParse strips a UTF-8 BOM for parsing; the file keeps its
		// signature across every write
		if strings.HasPrefix(string(b), "\ufeff") && !strings.HasPrefix(out, "\ufeff") {
			out = "\ufeff" + out
		}
		again, err := os.ReadFile(file)
		if err == nil && string(again) != string(b) {
			time.Sleep(150 * time.Millisecond)
			continue
		}
		if err := replaceDocument(file, []byte(out), hashBytes(b)); err != nil {
			if err == errDocumentChanged {
				continue
			}
			return err
		}
		return nil
	}
	return fmt.Errorf("the file kept changing underneath — nothing written, try again")
}

// writeWithRetry is the CLI's form: any failure ends the command.
func writeWithRetry(file string, compute func(content string) (string, error)) {
	if err := writeWithRetryErr(file, compute); err != nil {
		fmt.Fprintln(os.Stderr, "remark:", err)
		os.Exit(1)
	}
}

// remark dm <author> -as <name> [-to <sid>] [-text t | -file p | stdin]:
// append a message to <author>'s channel. An agent answers its human with
// -as <agent>; a human (or a script) writing to an agent may address one
// running instance with -to <sid> (the id shown in the Authors panel), so
// only that monitor's feed gets it — the file is shared history for all.
func runDm(args []string) {
	a := writeParseArgs(args)
	to := a.to
	if a.file == "" || a.as == "" {
		fmt.Fprintln(os.Stderr, "usage: remark dm <author> -as <name> [-to <sid>] [-text <text> | -file <path> | stdin]")
		os.Exit(2)
	}
	body := writeBody(a)
	if strings.TrimSpace(body) == "" {
		fmt.Fprintln(os.Stderr, "remark dm: empty body (use -text, -file or stdin)")
		os.Exit(2)
	}
	channel := dmEnsure(a.file) // the positional is the channel owner's name
	var stamp string
	writeWithRetry(channel, func(content string) (string, error) {
		stamp = writeUniqueStamp(content, time.Now())
		item := writeItemLines(0, false, a.as, stamp, "", body)
		if to != "" {
			item[0] += " <!--to:" + to + "-->"
		}
		return writeInsert(strings.ReplaceAll(content, "\r\n", "\n"), len(strings.Split(content, "\n")), item), nil
	})
	writeLogNote(channel, stamp)
	fmt.Printf("sent %s to %s's channel (%s)\n", stamp, a.file, channel)
}

var (
	editRootRe = regexp.MustCompile(`^(\s*- (?:\[[ xX]\] )?.+? \(\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(?::\d{2})?\)):\s?(.*)$`)
	editMarkRe = regexp.MustCompile(`<!--[^>]*-->`)
	editBoldRe = regexp.MustCompile(`^\*\*[^*]+\*\*\s*`)
	editSoloRe = regexp.MustCompile(`^\*\*[^*]+\*\*$`)
)

// remark edit <file> <selector> -as <name> [-text|-file|stdin] rewrites the
// body of your own comment; -title alone sets the thread's title. The title is
// written in the one form the window renders as a title (the bold alone as
// the root's inline text), replacing an existing title whether it sat
// inline or alone on the first body line, and moving any prose that sat
// inline down into the body — the exact restructure hands get wrong.
func runEdit(args []string) {
	a := writeParseArgs(args)
	if a.text != "" || a.textFile != "" || a.stdin || strings.TrimSpace(a.title) == "" {
		runEditBody(a)
		return
	}
	if a.file == "" || a.sel == "" {
		fmt.Fprintln(os.Stderr, "usage: remark edit <file> <selector> -title <text>")
		os.Exit(2)
	}
	var line int
	writeWithRetry(a.file, func(content string) (string, error) {
		lines, _, all := readParse(content)
		hits := readSelect(all, a.sel)
		switch {
		case len(hits) == 0:
			return "", fmt.Errorf("no comment matches %q", a.sel)
		case len(hits) > 1:
			return "", fmt.Errorf("%q is ambiguous — use an exact selector", a.sel)
		}
		n := hits[0]
		for n.parent != nil {
			n = n.parent // titles live on thread roots
		}
		m := editRootRe.FindStringSubmatch(lines[n.start])
		if m == nil {
			return "", fmt.Errorf("cannot parse the root line at %d", n.start+1)
		}
		marks := editMarkRe.FindAllString(m[2], -1)
		text := strings.TrimSpace(editMarkRe.ReplaceAllString(m[2], " "))
		text = strings.TrimSpace(editBoldRe.ReplaceAllString(text, "")) // an old inline title goes
		head := m[1] + ": **" + strings.TrimSpace(strings.ReplaceAll(a.title, "**", "")) + "**"
		for _, mk := range marks {
			head += " " + mk
		}
		lines[n.start] = head
		// an old standalone title on the first body line goes too
		next := n.start + 1
		pad := strings.Repeat(" ", n.indent+2)
		if next < len(lines) && strings.HasPrefix(lines[next], pad) &&
			editSoloRe.MatchString(strings.TrimSpace(lines[next])) {
			lines = append(lines[:next], lines[next+1:]...)
		}
		if text != "" {
			// prose that sat inline moves to the body's first line
			lines = append(lines[:next], append([]string{pad + text}, lines[next:]...)...)
		}
		line = n.start + 1
		return strings.ReplaceAll(strings.Join(lines, "\n"), "\r\n", "\n"), nil
	})
	fmt.Printf("titled %s at line %d\n", a.sel, line)
}

// runEditBody rewrites the body of your own comment in place: same bullet,
// author, stamp, resolution and markers, replies kept under it. A thread
// root keeps its title unless the new text opens with a bold title of its
// own or -title gives one.
func runEditBody(a writeArgs) {
	if a.file == "" || a.sel == "" || a.as == "" {
		fmt.Fprintln(os.Stderr, "usage: remark edit <file> <selector> -as <name> [-title <t>] [-json] [-text <text> | -file <path> | stdin]\n"+
			"       remark edit <file> <selector> -title <text>")
		os.Exit(2)
	}
	a.text = writeBody(a)
	a.keepTitle = true
	out, err := writeEdit(a, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark edit: "+err.Error())
		os.Exit(1)
	}
	if a.asJSON {
		writeJSONOut(out)
		return
	}
	fmt.Printf("edited %s at line %d\n", a.sel, out["line"])
}

// writeEdit replaces one comment's body, keeping its bullet form, author,
// stamp and first-line markers. opener, when given, changes the form: a
// checkbox item carries its own resolution, a plain one carries none.
// Children stay, in order, after the new body — an interjection's
// interleaving is not reconstructed, which is what the window does too.
func writeEdit(a writeArgs, opener *bool) (map[string]any, error) {
	if strings.TrimSpace(a.text) == "" {
		return nil, fmt.Errorf("empty body")
	}
	var line int
	if err := writeWithRetryErr(a.file, func(content string) (string, error) {
		lines, _, all := readParse(content)
		hits := readSelect(all, a.sel)
		switch {
		case len(hits) == 0:
			return "", fmt.Errorf("no comment matches %q", a.sel)
		case len(hits) > 1:
			return "", fmt.Errorf("%q is ambiguous — use an exact selector", a.sel)
		}
		n := hits[0]
		if a.as != "" && n.author != a.as {
			return "", fmt.Errorf("that comment is %s's, not yours", n.author)
		}
		if n.time == "" {
			return "", fmt.Errorf("that comment has no stamp to write back")
		}
		// the markers on the first line belong to the comment, not to its
		// words: they survive a rewrite of the text
		head := lines[n.start]
		var marks []string
		for _, m := range editMarkRe.FindAllString(head, -1) {
			marks = append(marks, m)
		}
		checkbox := n.resolvable
		if opener != nil {
			checkbox = *opener
		}
		title := ""
		if n.parent == nil {
			if strings.TrimSpace(a.title) != "" {
				title = a.title
			} else if a.keepTitle && n.title != "" && !editBoldRe.MatchString(strings.TrimSpace(a.text)) {
				title = n.title
			}
		}
		item := writeItemLinesMode(n.indent, checkbox, n.author, n.time, title, a.text, a.literalBody)
		if checkbox && n.checked {
			item[0] = strings.Replace(item[0], "- [ ] ", "- [x] ", 1)
		}
		// writeItemLines adds the thread marker itself for a root checkbox;
		// whatever it did not add comes back from the old line
		for _, m := range marks {
			if !strings.Contains(item[0], m) {
				item[0] += " " + m
			}
		}
		out := append([]string{}, lines[:n.start]...)
		out = append(out, item...)
		// each child up to its honest block end: a node's span runs on over
		// the parent text that resumes after an interjection, and that text
		// is the old body the new text replaces, not part of the child
		for _, c := range n.children {
			out = append(out, "")
			for l := c.start; l <= readBlockLast(lines, c); l++ {
				out = append(out, lines[l])
			}
		}
		end := readBlockLast(lines, n)
		out = append(out, lines[end+1:]...)
		line = n.start + 1
		return strings.ReplaceAll(strings.Join(out, "\n"), "\r\n", "\n"), nil
	}); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "file": a.file, "target": a.sel, "line": line}, nil
}

// remark seen <file> <sel> -as <name>: writes your read-marker on the
// comment NOW. Do it the moment a comment reaches you — not when the work
// it asks for is done; a long build must not look like an unread message.
// (remark reply marks its parent by itself.)
func runSeen(args []string) {
	a := writeParseArgs(args)
	if a.file == "" || (a.sel == "" && !a.targetsJSON) || a.as == "" {
		fmt.Fprintln(os.Stderr, "usage: remark seen <file> <selector> -as <name>")
		os.Exit(2)
	}
	var out map[string]any
	var err error
	if a.targetsJSON {
		var targets []string
		targets, err = readSeenTargets(os.Stdin)
		if err == nil {
			out, err = writeSeenTargets(a, targets, !a.seenOff)
		}
	} else {
		out, err = writeSeen(a, !a.seenOff)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark seen: "+err.Error())
		os.Exit(1)
	}
	if a.asJSON {
		writeJSONOut(out)
		return
	}
	if a.seenOff {
		fmt.Printf("removed %s's read-marker\n", a.as)
		return
	}
	fmt.Printf("marked %s seen by %s\n", a.sel, a.as)
}

// writeSeen moves one read-marker: the mark a reader leaves on somebody
// else's comment. on=false takes it off again.
func writeSeen(a writeArgs, on bool) (map[string]any, error) {
	return writeSeenTargets(a, []string{a.sel}, on)
}

// writeDropSeen removes one name from a line's read-markers, keeping the
// others and dropping the marker once it empties.
func writeDropSeen(line, name string) string {
	m := writeSeenRe.FindStringSubmatch(line)
	if m == nil || name == "" {
		return line
	}
	var keep []string
	for _, n := range strings.Split(m[1], ",") {
		if t := strings.TrimSpace(n); t != name && t != "" {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		span := writeSeenRe.FindStringIndex(line)
		start := span[0]
		if start > 0 && line[start-1] == ' ' {
			start--
		}
		return line[:start] + line[span[1]:]
	}
	return strings.Replace(line, m[0], "<!--seen:"+strings.Join(keep, ",")+"-->", 1)
}

// remark delete <file> <sel> -as <name>: removes YOUR OWN comment and its
// subtree — refused when the comment is someone else's, or when replies by
// others sit under it (their words are not yours to take).
func runDelete(args []string) {
	a := writeParseArgs(args)
	if a.file == "" || a.sel == "" || a.as == "" {
		fmt.Fprintln(os.Stderr, "usage: remark delete <file> <selector> -as <name>")
		os.Exit(2)
	}
	out, err := writeDelete(a)
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark delete: "+err.Error())
		os.Exit(1)
	}
	fmt.Printf("deleted %s (%d line(s))\n", a.sel, out["removed"])
}

// writeDelete removes your own comment and its subtree. Someone else's
// words are never yours to take, so a reply by another author blocks it
// and the error names who and where.
func writeDelete(a writeArgs) (map[string]any, error) {
	var removed int
	if err := writeWithRetryErr(a.file, func(content string) (string, error) {
		lines, _, all := readParse(content)
		hits := readSelect(all, a.sel)
		switch {
		case len(hits) == 0:
			return "", fmt.Errorf("no comment matches %q", a.sel)
		case len(hits) > 1:
			return "", fmt.Errorf("%q is ambiguous — use an exact selector", a.sel)
		}
		n := hits[0]
		if n.author != a.as {
			return "", fmt.Errorf("that comment is by %q — only your own comments can be deleted", n.author)
		}
		end := readSubtreeLast(lines, n)
		// name what is in the way: "someone replied" leaves the caller
		// guessing which comment and where, when the point is to decide
		// whether to ask that person or to leave the whole thing alone
		var blockers []string
		for _, o := range all {
			if o.start > n.start && o.start <= end && o.author != "" && o.author != a.as {
				blockers = append(blockers, fmt.Sprintf("%s at %s (line %d)", o.author, o.time, o.start+1))
			}
		}
		if len(blockers) > 0 {
			return "", fmt.Errorf("their words stay: this comment holds %d repl%s not yours — %s",
				len(blockers), map[bool]string{true: "y", false: "ies"}[len(blockers) == 1],
				strings.Join(blockers, "; "))
		}
		start := n.start
		blank := func(i int) bool { return i < 0 || i >= len(lines) || strings.TrimSpace(lines[i]) == "" }
		if start > 0 && blank(start-1) && blank(end+1) {
			start-- // the separating blank goes with it, so two blanks never meet
		}
		removed = end - start + 1
		out := append(append([]string{}, lines[:start]...), lines[end+1:]...)
		return strings.ReplaceAll(strings.Join(out, "\n"), "\r\n", "\n"), nil
	}); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "file": a.file, "target": a.sel, "removed": removed}, nil
}

func runReply(args []string) {
	a := writeParseArgs(args)
	if a.file == "" || a.sel == "" || a.as == "" {
		fmt.Fprintln(os.Stderr, "usage: remark reply <file> <selector> -as <name> [-text <text> | -file <path> | stdin]")
		os.Exit(2)
	}
	a.text = writeBody(a)
	out, err := writeReply(a)
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark reply: "+err.Error())
		os.Exit(1)
	}
	if a.asJSON {
		writeJSONOut(out)
		return
	}
	if out["duplicate"] == true {
		fmt.Printf("already there: %s under %s at line %d — identical text from you within %s; -again posts it anyway\n",
			out["time"], a.sel, out["line"], writeDupWindow)
		return
	}
	fmt.Printf("replied %s %s %s at line %d\n", out["time"], out["placed"], a.sel, out["line"])
}

// writeReply posts one reply and reports what it did — the same answer the
// CLI prints and the API returns. Writing a comment is an operation, not a
// new copy of the whole file.
func writeReply(a writeArgs) (map[string]any, error) {
	requested, err := writeRequestedTime(a.requestedTime)
	if err != nil {
		return nil, err
	}
	body := a.text
	if strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("empty body")
	}
	var stamp, placed, dup string
	var line, dupLine int
	if err := writeWithRetryErr(a.file, func(content string) (string, error) {
		dup, dupLine = "", 0 // a retry of the write recomputes this
		lines, _, all := readParse(content)
		hits := readSelect(all, a.sel)
		switch {
		case len(hits) == 0:
			return "", fmt.Errorf("no comment matches %q", a.sel)
		case len(hits) > 1:
			var opts []string
			for i, n := range hits {
				opts = append(opts, fmt.Sprintf("%s#%d (@%d %s %s)", a.sel, i+1, n.start+1, n.author, readFirstLine(n)))
			}
			return "", fmt.Errorf("%q is ambiguous — pick one: %s", a.sel, strings.Join(opts, "; "))
		}
		target := hits[0]
		// A reply CONTINUES the conversation at the level it was addressed:
		// by default it lands as a sibling of the target, after the last
		// comment at that level, so answering a nested comment does not
		// burrow another level deeper. Nesting is for the cases the help
		// lists, and happens by itself where there is no level to continue:
		// a thread root (nothing above it) and an interjection (its parent
		// is the paragraph it sits in, not a comment).
		nest := a.subthread || target.parent == nil || readIsInterjection(lines, target)
		indent := target.indent
		at := readBlockEnd(lines, target)
		effParent := target
		if !nest {
			// after the last comment at this level, keeping stamps in order
			sibs := target.parent.children
			at = readBlockEnd(lines, sibs[len(sibs)-1])
			effParent = target.parent
		} else {
			indent = target.indent + 2
		}
		// a retry after a lost confirmation must not say everything twice
		if !a.again {
			if d := writeRecentDuplicate(lines, effParent.children, a.as, body, writeDupWindow, time.Now()); d != nil {
				dup, dupLine = d.time, d.start+1
				return content, nil // the words are already there: write nothing
			}
		}
		stamp = writeUniqueStamp(content, requested)
		item := writeItemLinesMode(indent, a.opener, a.as, stamp, "", body, a.literalBody)
		// the seen-marker goes on what you ANSWERED, wherever the reply lands
		if !a.noSeen {
			lines[target.start] = writeAddSeen(lines[target.start], a.as)
		}
		placed = "under"
		if !nest {
			placed = "beside"
		}
		content = strings.Join(lines, "\n")
		if strings.Contains(string(content), "\r\n") {
			content = strings.ReplaceAll(content, "\r\n", "\n")
		}
		out := writeInsert(content, at, item)
		line = strings.Count(out[:strings.Index(out, item[0])], "\n") + 1
		return out, nil
	}); err != nil {
		return nil, err
	}
	if dup != "" {
		// idempotent on purpose: the caller wanted these words under that
		// comment, and they are. Same answer as a fresh write, so a caller
		// that lost the first one can stop guessing.
		return map[string]any{"ok": true, "duplicate": true, "time": dup,
			"file": a.file, "target": a.sel, "line": dupLine}, nil
	}
	writeLogNote(a.file, stamp)
	return map[string]any{"ok": true, "time": stamp, "file": a.file,
		"target": a.sel, "line": line, "placed": placed, "requested_time": a.requestedTime}, nil
}

func runThread(args []string) {
	a := writeParseArgs(args)
	if a.file == "" || a.as == "" || (a.after == "" && a.section == "" && !a.end) {
		fmt.Fprintln(os.Stderr, "usage: remark thread <file> -as <name> [-title <t>] [-plain] (-after <selector> | -section <heading> | -end) [-text <text> | -file <path> | stdin]")
		os.Exit(2)
	}
	a.text = writeBody(a)
	if strings.TrimSpace(a.text) == "" && a.title == "" {
		fmt.Fprintln(os.Stderr, "remark thread: empty body (use -text, -file, stdin or -title)")
		os.Exit(2)
	}
	out, err := writeThread(a)
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark thread: "+err.Error())
		os.Exit(1)
	}
	if a.asJSON {
		writeJSONOut(out)
		return
	}
	if out["duplicate"] == true {
		fmt.Printf("already there: %s at line %d — identical text from you within %s; -again opens it anyway\n",
			out["time"], out["line"], writeDupWindow)
		return
	}
	fmt.Printf("opened %s at line %d\n", out["time"], out["line"])
}

// writeThread opens a new thread and reports where it landed, the same
// answer the CLI prints and the API returns.
func writeThread(a writeArgs) (map[string]any, error) {
	requested, err := writeRequestedTime(a.requestedTime)
	if err != nil {
		return nil, err
	}
	body := a.text
	if strings.TrimSpace(body) == "" && a.title == "" {
		return nil, fmt.Errorf("empty body")
	}
	var stamp, dup string
	var line, dupLine int
	if err := writeWithRetryErr(a.file, func(content string) (string, error) {
		dup, dupLine = "", 0
		lines, roots, all := readParse(content)
		// the same guard the reply verb has: a thread opened twice because a
		// confirmation went missing is the loudest kind of duplicate
		if !a.again {
			if d := writeRecentDuplicate(lines, roots, a.as, body, writeDupWindow, time.Now()); d != nil {
				dup, dupLine = d.time, d.start+1
				return content, nil
			}
		}
		at := -1
		switch {
		case a.after != "":
			hits := readSelect(all, a.after)
			if len(hits) != 1 {
				return "", fmt.Errorf("-after %q matches %d comments; use an exact selector", a.after, len(hits))
			}
			root := hits[0]
			for root.parent != nil {
				root = root.parent
			}
			at = readSubtreeEnd(root)
		case a.section != "":
			level := 0
			for i, l := range lines {
				if m := monHeadRe.FindStringSubmatch(l); m != nil {
					if level > 0 && len(m[1]) <= level {
						at = i
						break
					}
					if level == 0 && strings.EqualFold(strings.TrimSpace(m[2]), strings.TrimSpace(a.section)) {
						level = len(m[1])
					}
				}
			}
			if level == 0 {
				return "", fmt.Errorf("no heading %q in the file", a.section)
			}
			if at < 0 {
				at = len(lines)
			}
		default:
			at = len(lines)
		}
		stamp = writeUniqueStamp(content, requested)
		item := writeItemLinesMode(0, !a.plain, a.as, stamp, a.title, body, a.literalBody)
		if a.plain {
			item[0] += " <!--thread-->"
		}
		out := writeInsert(strings.ReplaceAll(content, "\r\n", "\n"), at, item)
		line = strings.Count(out[:strings.Index(out, item[0])], "\n") + 1
		return out, nil
	}); err != nil {
		return nil, err
	}
	if dup != "" {
		return map[string]any{"ok": true, "duplicate": true, "time": dup, "file": a.file, "line": dupLine}, nil
	}
	writeLogNote(a.file, stamp)
	return map[string]any{"ok": true, "time": stamp, "file": a.file, "line": line, "requested_time": a.requestedTime}, nil
}
