package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A thread can sit under an item of an ordinary document list, nested at
// that item's text column: the list resumes below it. The CLI reads it as a
// thread like any other, a reply nests under its root, and the list lines
// around it stay out of it.
const listThreadDoc = "# T\n\n" +
	"- one\n" +
	"  - one.a\n\n" +
	"  - [ ] Bouke (2026-10-26 10:00:00): **Under one** <!--thread-->\n" +
	"    the question\n\n" +
	"- two\n" +
	"  - Me (2026-10-26 09:00:00): an authored task line, not a thread\n" +
	"- three\n\n" +
	"After the list.\n"

func TestThreadUnderListItem(t *testing.T) {
	_, roots, all := readParse(listThreadDoc)
	if len(roots) != 1 {
		t.Fatalf("roots = %d, want 1", len(roots))
	}
	r := roots[0]
	if r.indent != 2 || r.title != "Under one" || r.author != "Bouke" {
		t.Errorf("root = indent %d title %q author %q", r.indent, r.title, r.author)
	}
	if len(all) != 1 {
		t.Errorf("comments = %d, want 1 (list lines around the thread are not comments)", len(all))
	}

	items := monParse(listThreadDoc)
	if len(items) != 1 || !items[0].isRoot() || items[0].Thread != "Under one" || items[0].Root != "2026-10-26 10:00:00" {
		t.Fatalf("monitor items = %+v", items)
	}
	if !strings.Contains(items[0].Text, "the question") {
		t.Errorf("root text %q lost its body", items[0].Text)
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "talk.md")
	if err := os.WriteFile(p, []byte(listThreadDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	a := writeParseArgs([]string{p, "2026-10-26 10:00:00", "-as", "Tester", "-text", "MINE"})
	if _, err := writeReply(a); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	md := string(b)
	lines := strings.Split(md, "\n")
	at := -1
	for i, l := range lines {
		if strings.Contains(l, "MINE") {
			at = i
		}
	}
	if at < 0 || !strings.HasPrefix(lines[at], "    - ") || strings.HasPrefix(lines[at], "     ") {
		t.Fatalf("reply not nested under the root at indent 4:\n%s", md)
	}
	if strings.Index(md, "MINE") > strings.Index(md, "- two") {
		t.Errorf("reply landed after the list resumed:\n%s", md)
	}
	_, roots, all = readParse(md)
	if len(roots) != 1 || len(all) != 2 || all[1].parent != roots[0] {
		t.Errorf("after the reply: roots %d, comments %d", len(roots), len(all))
	}
}
