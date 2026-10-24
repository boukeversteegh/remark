package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Plain markdown task-list checkboxes — "- [ ] buy milk" in the document's
// prose or inside a comment's body, as opposed to a comment's own
// resolution box. The window ticks them through the check verb, and a
// monitor reports a flip as an edit naming the line.

// taskLineRe matches a task-list line: a list marker, then the box
var taskLineRe = regexp.MustCompile(`^(\s*(?:[-*+]|\d+[.)])\s+\[)([ xX])(\].*)$`)

// monTask is one task-list line as a monitor remembers it
type monTask struct {
	Line    int    `json:"line"` // 1-based
	Text    string `json:"text"` // the full line as it reads now
	Checked bool   `json:"checked"`
	Key     string `json:"key"` // the line with its box blanked, plus occurrence
	Section string `json:"section,omitempty"`
	Thread  string `json:"thread,omitempty"`
	Root    string `json:"root,omitempty"`
}

// taskBlank is a task line with its box state removed: the identity of the
// line across a tick, so the tick itself is not a change of identity
func taskBlank(line string) string {
	return strings.TrimSpace(taskLineRe.ReplaceAllString(line, "${1} ${3}"))
}

// monTasks lists the task-list lines of content outside code fences that
// are not comments. A line inside a comment's body carries that thread.
func monTasks(content string) []*monTask {
	lines, roots, all := readParse(content)
	_ = roots
	// the comment that owns each line: its own span or a resumed tail
	owner := map[int]*readNode{}
	for _, n := range all {
		for i := n.start; i < n.ownEnd; i++ {
			owner[i] = n
		}
		for _, t := range n.tails {
			for i := t[0]; i < t[1]; i++ {
				owner[i] = n
			}
		}
	}
	var out []*monTask
	occ := map[string]int{}
	section := ""
	inFence := false
	for i, l := range lines {
		if monFenceRe.MatchString(l) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := monHeadRe.FindStringSubmatch(l); m != nil {
			section = strings.TrimSpace(m[2])
			continue
		}
		m := taskLineRe.FindStringSubmatch(l)
		if m == nil || readIsCommentLine(l) {
			continue
		}
		blank := taskBlank(l)
		k := fmt.Sprintf("%s#%d", blank, occ[blank])
		occ[blank]++
		t := &monTask{Line: i + 1, Text: l, Checked: m[2] != " ", Key: k, Section: section}
		if n := owner[i]; n != nil {
			r := n
			for r.parent != nil {
				r = r.parent
			}
			t.Root = r.time
			t.Thread = r.title
		}
		out = append(out, t)
	}
	return out
}

// monTaskDiff reports every task line whose box flipped as an edit event.
// The actor comes from the check log when the window or a verb wrote it;
// a tick typed in an editor has no recorded actor.
func monTaskDiff(path, file string, old, cur []*monTask) []monEvent {
	if old == nil {
		return nil // nothing known to compare against
	}
	prev := map[string]*monTask{}
	for _, t := range old {
		prev[t.Key] = t
	}
	var evs []monEvent
	for _, t := range cur {
		p := prev[t.Key]
		if p == nil || p.Checked == t.Checked {
			continue
		}
		evs = append(evs, monEvent{Type: "edit", File: file, Author: checkActor(path, t.Text),
			Checked: t.Checked, Line: t.Line, Text: t.Text,
			Section: t.Section, Thread: t.Thread, Root: t.Root})
	}
	return evs
}

// taskBoxesOnly reports whether a and b differ in task-list boxes alone —
// a comment whose only change is a tick is not a new comment
func taskBoxesOnly(a, b string) bool {
	if a == b {
		return false
	}
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	if len(al) != len(bl) {
		return false
	}
	for i := range al {
		if al[i] != bl[i] && taskBlank(al[i]) != taskBlank(bl[i]) {
			return false
		}
		if al[i] != bl[i] && !taskLineRe.MatchString(al[i]) {
			return false
		}
	}
	return true
}

// the check log: who ticked which line, so a monitor can name the actor
// and an agent's own ticks never wake it
func checkLogPath() string { return filepath.Join(filepath.Dir(monWritesLog()), "checks.log") }

func checkLogNote(file, as, line string) {
	abs, _ := filepath.Abs(file)
	p := checkLogPath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		b, _ := json.Marshal([]string{strings.ToLower(abs), as, line})
		fmt.Fprintln(f, string(b))
		f.Close()
	}
}

func checkActor(path, line string) string {
	abs, _ := filepath.Abs(path)
	abs = strings.ToLower(abs)
	f, err := os.Open(checkLogPath())
	if err != nil {
		return ""
	}
	defer f.Close()
	who := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e []string
		if json.Unmarshal(sc.Bytes(), &e) == nil && len(e) == 3 && e[0] == abs && e[2] == line {
			who = e[1] // the latest entry wins
		}
	}
	return who
}

// writeCheck ticks or unticks the task-list box on one line. The caller
// names the line as it saw it; when the file moved since, the same text
// nearest the hinted line is the one meant, and no match is a refusal.
func writeCheck(file string, line int, text string, checked bool, as string) (map[string]any, error) {
	want := strings.TrimSpace(text)
	var at int
	var now string
	if err := writeWithRetryErr(file, func(content string) (string, error) {
		lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
		at = -1
		inFence := false
		for i, l := range lines {
			if monFenceRe.MatchString(l) {
				inFence = !inFence
				continue
			}
			if inFence || strings.TrimSpace(l) != want || !taskLineRe.MatchString(l) || readIsCommentLine(l) {
				continue
			}
			if at < 0 || iabs(i+1-line) < iabs(at+1-line) {
				at = i
			}
		}
		if at < 0 {
			return "", fmt.Errorf("that checkbox line is no longer in the file as shown — reload")
		}
		box := " "
		if checked {
			box = "x"
		}
		lines[at] = taskLineRe.ReplaceAllString(lines[at], "${1}"+box+"${3}")
		now = lines[at]
		return strings.Join(lines, "\n"), nil
	}); err != nil {
		return nil, err
	}
	checkLogNote(file, as, now)
	return map[string]any{"ok": true, "file": file, "line": at + 1, "text": now, "checked": checked}, nil
}

func iabs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func handleVerbCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Line    int    `json:"line"`
		Text    string `json:"text"`
		Checked bool   `json:"checked"`
		As      string `json:"as"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" || req.Text == "" {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path and text are required"})
		return
	}
	mu := pathMutex(path)
	mu.Lock()
	defer mu.Unlock()
	out, err := writeCheck(path, req.Line, req.Text, req.Checked, req.As)
	if err != nil {
		jsonOut(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, out)
}
