package main

// remark read — print comment threads from the command line, addressed by
// their timestamps (timestamps are comment identity: seconds precision,
// forced unique at write time by the composer).
//
//	remark read <file>                 index: every thread root, one line
//	remark read <file> <time...>       the matching comment + its subtree
//	  -depth N    limit subtree depth below the target (0 = the node alone)
//	  -parents    print full ancestor bodies instead of one-line breadcrumbs
//
// A selector matches a timestamp at component boundaries, so "22:18:07",
// "21:11", or "2026-09-03 21:11" all address comments; when a selector is
// ambiguous the matches are listed one per line to pick from. Pre-seconds
// comments can share a stamp for real, so two exact forms exist and the
// listing prints both per match: "16:58#2" is the nth match in document
// order, "@1310" the comment that owns file line 1310.

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type readNode struct {
	author, time, text, section, title string
	indent                             int
	start, ownEnd                      int // 0-based line span of the comment's own lines
	// tails: the comment's text that resumes after an interjection, as
	// [start, end) line spans below its children
	tails               [][2]int
	checked, resolvable bool
	parent              *readNode
	children            []*readNode
}

func readParse(content string) (lines []string, roots []*readNode, all []*readNode) {
	// a UTF-8 BOM must not glue itself to the first heading; writes flow
	// through writeWithRetry, which puts it back
	content = strings.TrimPrefix(content, "\ufeff")
	lines = strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	section := ""
	inFence := false
	rootIndent := -1
	var stack []*readNode
	var last *readNode
	// cur owns the text lines being read: last, or an ancestor whose text
	// resumed below an interjection (then tailStart is where that began)
	var cur *readNode
	tailStart := -1

	closeLast := func(end int) {
		if last != nil && last.ownEnd == 0 {
			last.ownEnd = end
		}
		if cur != nil && tailStart >= 0 {
			cur.tails = append(cur.tails, [2]int{tailStart, end})
		}
		tailStart = -1
	}
	flush := func(end int) {
		closeLast(end)
		rootIndent = -1
		stack = nil
		last = nil
		cur = nil
	}
	// a text line belongs to the deepest comment shallower than it — the
	// window's rule (ui/parser.js parseItemTree). Text shallower than the
	// current comment's body ends that comment: its parent is talking again.
	own := func(i, indent int) {
		for len(stack) > 1 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 || stack[len(stack)-1] == cur {
			return
		}
		closeLast(i)
		cur = stack[len(stack)-1]
		tailStart = i
	}

	for i, line := range lines {
		if monFenceRe.MatchString(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := monHeadRe.FindStringSubmatch(line); m != nil {
			flush(i)
			section = strings.TrimSpace(m[2])
			continue
		}
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		isItem := false
		checked := false
		resolvable := false
		ind := 0
		text := ""
		if m := monItemRe.FindStringSubmatch(line); m != nil {
			isItem = true
			ind = len(m[1])
			text = m[3]
			checked = m[2] != " "
			resolvable = true
			if ind > 0 && !monNestedComment(text) {
				isItem = false // a nested task-list checkbox, not a comment
			}
		} else if m := monPlainRe.FindStringSubmatch(line); m != nil {
			ind = len(m[1])
			text = m[2]
			stripped := monSeenRe.ReplaceAllString(text, "")
			if monMarkerRe.MatchString(stripped) {
				isItem = true
			} else if _, ts, _, ok := monParseAuthor(monMarkerRe.ReplaceAllString(stripped, "")); ok && ts != "" {
				isItem = true
			}
			if !isItem {
				if rootIndent >= 0 && ind <= rootIndent {
					flush(i)
				} else if rootIndent >= 0 && last != nil {
					own(i, ind) // a plain list line in somebody's body
				}
				continue
			}
		}
		if isItem {
			raw := text
			text = strings.TrimSpace(monSeenRe.ReplaceAllString(text, ""))
			if ind == 0 {
				if !monIsRoot(text) {
					flush(i)
					continue
				}
				flush(i)
				rootIndent = 0
			} else if (rootIndent < 0 || ind <= rootIndent) && monNestedRoot(ind, raw) {
				flush(i)
				rootIndent = ind // a thread under a document list item
			} else if rootIndent < 0 {
				continue // nested item outside any thread (task list)
			} else if ind <= rootIndent {
				flush(i) // an authored list line beside the thread, not in it
				continue
			}
			closeLast(i)
			author, ts, rest, _ := monParseAuthor(monMarkerRe.ReplaceAllString(text, ""))
			n := &readNode{
				author: author, time: ts, text: strings.TrimSpace(rest),
				section: section, indent: ind, start: i,
				checked: checked && resolvable, resolvable: resolvable,
			}
			for len(stack) > 0 && stack[len(stack)-1].indent >= ind {
				stack = stack[:len(stack)-1]
			}
			if len(stack) > 0 {
				n.parent = stack[len(stack)-1]
				n.parent.children = append(n.parent.children, n)
			} else {
				roots = append(roots, n)
			}
			stack = append(stack, n)
			all = append(all, n)
			last = n
			cur = n
			continue
		}
		if rootIndent >= 0 && last != nil && strings.TrimSpace(line) != "" && indent > rootIndent {
			own(i, indent)
			// body line; a root's bold first body line names the thread
			if cur == last && last.parent == nil && last.title == "" {
				if tm := monTitleRe.FindStringSubmatch(strings.TrimSpace(line)); tm != nil && last.text == "" {
					last.title = tm[1]
				} else if tm := monTitleRe.FindStringSubmatch(last.text); tm != nil {
					last.title = tm[1]
				}
			}
			continue
		}
		if rootIndent >= 0 && strings.TrimSpace(line) != "" && indent <= rootIndent {
			flush(i)
		}
	}
	flush(len(lines))
	// titles for roots whose bold line sat inline
	for _, n := range roots {
		if n.title == "" {
			if tm := monTitleRe.FindStringSubmatch(n.text); tm != nil {
				n.title = tm[1]
			}
		}
	}
	return lines, roots, all
}

func readMatch(t, sel string) bool {
	if t == "" || sel == "" {
		return false
	}
	re, err := regexp.Compile(`(^|[ :\-])` + regexp.QuoteMeta(sel) + `($|[:\-])`)
	if err != nil {
		return false
	}
	return re.MatchString(t)
}

// readSelect resolves one selector against every comment: "@N" is the
// comment owning file line N, "sel#N" the nth timestamp match, anything
// else all timestamp matches (so the caller reports ambiguity).
func readSelect(all []*readNode, sel string) (hits []*readNode) {
	if strings.HasPrefix(sel, "@") {
		ln, err := strconv.Atoi(sel[1:])
		if err != nil {
			return nil
		}
		var best *readNode
		for _, n := range all { // deepest comment whose subtree spans line ln
			if n.start < ln && ln <= readSubtreeEnd(n) {
				if best == nil || n.start >= best.start {
					best = n
				}
			}
		}
		if best != nil {
			hits = append(hits, best)
		}
		return hits
	}
	nth := 0
	if i := strings.LastIndex(sel, "#"); i >= 0 {
		if v, err := strconv.Atoi(sel[i+1:]); err == nil && v > 0 {
			nth, sel = v, sel[:i]
		}
	}
	for _, n := range all {
		if readMatch(n.time, sel) {
			hits = append(hits, n)
		}
	}
	if nth > 0 {
		if nth > len(hits) {
			return nil
		}
		return hits[nth-1 : nth]
	}
	return hits
}

// readIsInterjection reports whether n sits INSIDE its parent's own text —
// a comment anchored to a paragraph rather than following the parent's body.
// Such a comment has no conversational level to continue: what comes after it
// is the parent still talking, so a reply to it can only nest. Detected by
// looking for more of the parent's body text after n's subtree.
func readIsInterjection(lines []string, n *readNode) bool {
	if n == nil || n.parent == nil {
		return false
	}
	bodyIndent := n.parent.indent + 2
	// a comment's own lines run to the NEXT item, which swallows any parent
	// text sitting between them — so read the raw lines from n onwards rather
	// than trusting the node's span
	for i := n.start + 1; i <= readSubtreeEnd(n.parent) && i < len(lines); i++ {
		l := lines[i]
		if strings.TrimSpace(l) == "" {
			continue
		}
		indent := len(l) - len(strings.TrimLeft(l, " "))
		if indent < bodyIndent {
			break // out of the parent's body entirely
		}
		if indent != bodyIndent {
			continue // deeper: a nested comment or somebody's own body
		}
		if readIsCommentLine(l) {
			continue // a sibling comment, not the parent talking
		}
		return true // the parent's own text resumes below n
	}
	return false
}

// readBlockEnd is the line index just past everything belonging to n — its
// own text and its nested comments — stopping where the indent falls back to
// n's level or above. Unlike readSubtreeEnd it does not run on into the
// parent's own text, so it is the honest place to insert after n.
func readBlockEnd(lines []string, n *readNode) int {
	end := n.start + 1
	for i := n.start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue // a blank line does not end the block
		}
		indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " "))
		if indent <= n.indent {
			break
		}
		end = i + 1
	}
	return end
}

// readBlockLast is the last line of n's block (readBlockEnd), blank
// separators excluded — the span to rewrite or remove when n changes.
func readBlockLast(lines []string, n *readNode) int {
	end := readBlockEnd(lines, n) - 1
	for end > n.start && strings.TrimSpace(lines[end]) == "" {
		end--
	}
	return end
}

// readIsCommentLine reports whether a list line is a signed comment rather
// than body content (a plain bullet, a task box, a table row).
func readIsCommentLine(l string) bool {
	var text string
	if m := monItemRe.FindStringSubmatch(l); m != nil {
		text = m[3]
	} else if m := monPlainRe.FindStringSubmatch(l); m != nil {
		text = m[2]
	} else {
		return false
	}
	text = strings.TrimSpace(monSeenRe.ReplaceAllString(text, ""))
	if monMarkerRe.MatchString(text) {
		return true
	}
	_, ts, _, ok := monParseAuthor(monMarkerRe.ReplaceAllString(text, ""))
	return ok && ts != ""
}

// readSubtreeLast returns the last line the subtree actually occupies.
// readSubtreeEnd points AT the line that ends it — the next item, or the
// end of the file — which is the right place to INSERT but one line too
// far for anything that removes or rewrites a block. Blank separators
// belong to neither block, so they are not included either.
func readSubtreeLast(lines []string, n *readNode) int {
	end := readSubtreeEnd(n) - 1
	if end >= len(lines) {
		end = len(lines) - 1
	}
	for end > n.start && strings.TrimSpace(lines[end]) == "" {
		end--
	}
	return end
}

func readSubtreeEnd(n *readNode) int {
	end := n.ownEnd
	for _, t := range n.tails {
		end = max(end, t[1])
	}
	for _, c := range n.children {
		end = max(end, readSubtreeEnd(c))
	}
	return end
}

// readCountBelow counts the COMMENTS under n. A bare reply — reader tags, an
// emoji reaction, or both — belongs to its parent rather than being a comment,
// so counting it would promise a reply that nobody wrote.
func readCountBelow(lines []string, n *readNode) int {
	c := 0
	for _, ch := range n.children {
		if _, bare := readNodeTags(lines, ch); bare {
			continue
		}
		c += 1 + readCountBelow(lines, ch)
	}
	return c
}

// readReactions gathers the emoji given to n by its bare replies, so an index
// line can show them instead of silently dropping them.
func readReactions(lines []string, n *readNode) []string {
	var out []string
	for _, ch := range n.children {
		if _, bare := readNodeTags(lines, ch); !bare {
			continue
		}
		out = tagUnion(out, tagEmoji(readNodeBody(lines, ch)))
	}
	return out
}

func readFirstLine(n *readNode) string {
	s := n.title
	if s == "" {
		s = n.text
	}
	if len(s) > 72 {
		s = s[:72] + "…"
	}
	return s
}

func readPrintOwn(lines []string, n *readNode) {
	end := n.ownEnd
	for end > n.start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	for i := n.start; i < end; i++ {
		fmt.Printf("%5d│ %s\n", i+1, lines[i])
	}
}

// readPrintTails prints n's text that resumes below an interjection, under
// a line naming whose it is: by indent alone it reads as the last reply's
func readPrintTails(lines []string, n *readNode) {
	for _, t := range n.tails {
		end := t[1]
		for end > t[0] && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		if end <= t[0] {
			continue
		}
		fmt.Printf("     │ %s↩ %s (%s) continues:\n", strings.Repeat(" ", n.indent+2), n.author, n.time)
		for i := t[0]; i < end; i++ {
			fmt.Printf("%5d│ %s\n", i+1, lines[i])
		}
	}
}

func readPrintTree(lines []string, n *readNode, depth int) {
	readPrintOwn(lines, n)
	if depth == 0 {
		if c := readCountBelow(lines, n); c > 0 {
			fmt.Printf("     │ %s… %d deeper repl%s hidden (raise -depth)\n",
				strings.Repeat(" ", n.indent+2), c, map[bool]string{true: "y", false: "ies"}[c == 1])
		}
		readPrintTails(lines, n)
		return
	}
	for _, ch := range n.children {
		readPrintTree(lines, ch, depth-1)
	}
	readPrintTails(lines, n)
}

func runRead(args []string) {
	depth := 1 << 30
	parents := false
	asJSON, source := false, false
	var file string
	var sels []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-json" || a == "--json":
			asJSON = true
		case a == "-source" || a == "--source":
			source = true
		case a == "-depth" || a == "--depth":
			if i+1 < len(args) {
				if v, err := strconv.Atoi(args[i+1]); err == nil {
					depth = v
				}
				i++
			}
		case a == "-parents" || a == "--parents":
			parents = true
		case file == "":
			file = a
		default:
			sels = append(sels, a)
		}
	}
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: remark read <file> [time...] [-depth N] [-parents]")
		os.Exit(2)
	}
	if source && !asJSON || asJSON && (len(sels) > 0 || parents || depth != 1<<30) {
		fmt.Fprintln(os.Stderr, "remark read: -json reads the complete file; -source requires -json")
		os.Exit(2)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark read:", err)
		os.Exit(1)
	}
	if asJSON {
		doc, err := conversationJSON(data, source)
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(doc)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "remark read:", err)
			os.Exit(1)
		}
		return
	}
	lines, roots, all := readParse(string(data))

	if len(sels) == 0 { // index: one line per thread root
		section := "\x00"
		for _, r := range roots {
			if r.section != section {
				section = r.section
				if section != "" {
					fmt.Printf("\n# %s\n", section)
				}
			}
			state := " - "
			if r.resolvable {
				state = "[ ]"
				if r.checked {
					state = "[x]"
				}
			}
			n := readCountBelow(lines, r)
			extra := ""
			if re := readReactions(lines, r); len(re) > 0 {
				extra = "  " + strings.Join(re, "")
			}
			fmt.Printf("%s %-19s  %-12s %s  (%d repl%s)%s\n", state, r.time, r.author,
				readFirstLine(r), n, map[bool]string{true: "y", false: "ies"}[n == 1], extra)
		}
		return
	}

	seen := map[*readNode]bool{}
	for _, sel := range sels {
		hits := readSelect(all, sel)
		switch {
		case len(hits) == 0:
			fmt.Printf("no comment matches %q\n", sel)
		case len(hits) > 1:
			fmt.Printf("%q is ambiguous — %d matches, pick one by ordinal or line:\n", sel, len(hits))
			w := len(sel) + 1 + len(strconv.Itoa(len(hits)))
			for i, n := range hits {
				fmt.Printf("  %-*s  @%-5d  %-19s  %-12s %s\n", w, fmt.Sprintf("%s#%d", sel, i+1), n.start+1,
					n.time, n.author, readFirstLine(n))
			}
		default:
			n := hits[0]
			if seen[n] {
				continue
			}
			seen[n] = true
			// ancestry: full bodies with -parents, else one-line breadcrumbs
			var chain []*readNode
			for p := n.parent; p != nil; p = p.parent {
				chain = append([]*readNode{p}, chain...)
			}
			if n.section != "" {
				fmt.Printf("# %s\n", n.section)
			}
			for _, p := range chain {
				if parents {
					readPrintOwn(lines, p)
				} else {
					fmt.Printf("    ↳ %-19s  %-12s %s\n", p.time, p.author, readFirstLine(p))
				}
			}
			readPrintTree(lines, n, depth)
		}
	}
}
