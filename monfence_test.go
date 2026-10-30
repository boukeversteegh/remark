package main

import (
	"strings"
	"testing"
)

// A comment whose body is only a code block is written "Author (ts):" with
// the fence below it. The monitor reports its code as its text, and two such
// comments by one author are two comments, each reported.
func TestMonitorCodeOnlyComment(t *testing.T) {
	const doc = "# T\n\n" +
		"- [ ] Bouke (2026-10-27 10:00:00): **Root** <!--thread-->\n" +
		"  the question\n\n" +
		"  - Me (2026-10-27 10:01:00):\n\n" +
		"    ```go\n" +
		"    fmt.Println(\"first\")\n" +
		"    ```\n"
	items := monParse(doc)
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if got := items[1].Text; !strings.Contains(got, `fmt.Println("first")`) || !strings.Contains(got, "```go") {
		t.Errorf("code-only comment text = %q, want its code block", got)
	}
	if items[1].Parent != "2026-10-27 10:00:00" {
		t.Errorf("parent = %q", items[1].Parent)
	}

	const more = doc + "\n" +
		"  - Me (2026-10-27 10:02:00):\n\n" +
		"    ```go\n" +
		"    fmt.Println(\"second\")\n" +
		"    ```\n"
	evs := monDiff("talk.md", items, monParse(more))
	if len(evs) != 1 || evs[0].Type != "comment" || !strings.Contains(evs[0].Text, "second") {
		t.Fatalf("events for a second code-only comment = %+v, want one comment event with its code", evs)
	}
}
