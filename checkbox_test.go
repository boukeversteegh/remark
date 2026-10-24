package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const taskDoc = "# Plan\n\n- [ ] buy milk\n- [x] call Bob\n\n```\n- [ ] in a fence\n```\n\n" +
	"- [ ] Bouke (2026-10-16 09:00:00): **Todo** <!--thread-->\n  - [ ] review the PR\n\n" +
	"  - Claude (2026-10-16 09:01:00): done\n"

func TestMonTasksSkipsCommentsAndFences(t *testing.T) {
	var got []string
	for _, tk := range monTasks(taskDoc) {
		got = append(got, tk.Text)
	}
	want := []string{"- [ ] buy milk", "- [x] call Bob", "  - [ ] review the PR"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("task lines: got %q, want %q", got, want)
	}
	if tk := monTasks(taskDoc)[2]; tk.Root != "2026-10-16 09:00:00" || tk.Thread != "Todo" {
		t.Errorf("a task in a comment body carries its thread, got root %q thread %q", tk.Root, tk.Thread)
	}
}

func TestWriteCheckAndMonitorEdit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	p := filepath.Join(dir, "plan.md")
	if err := os.WriteFile(p, []byte(taskDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	before := monTasks(taskDoc)
	beforeItems := monParse(taskDoc)
	// the line moved down by one since the window rendered it: the hint is
	// off, the text still finds it
	if _, err := writeCheck(p, 2, "- [ ] buy milk", true, "Bouke"); err != nil {
		t.Fatal(err)
	}
	if _, err := writeCheck(p, 12, "  - [ ] review the PR", true, "Bouke"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.Contains(s, "- [x] buy milk") || !strings.Contains(s, "  - [x] review the PR") {
		t.Fatalf("boxes not ticked:\n%s", s)
	}
	if !strings.Contains(s, "```\n- [ ] in a fence\n```") {
		t.Errorf("a box inside a fence changed:\n%s", s)
	}
	evs := monTaskDiff(p, "plan.md", before, monTasks(s))
	if len(evs) != 2 {
		t.Fatalf("want 2 edit events, got %+v", evs)
	}
	e := evs[0]
	if e.Type != "edit" || e.Line != 3 || e.Text != "- [x] buy milk" || !e.Checked || e.Author != "Bouke" {
		t.Errorf("edit event: %+v", e)
	}
	// the tick inside the comment is reported as that edit, not as a new comment
	for _, ev := range monDiff("plan.md", beforeItems, monParse(s)) {
		if ev.Type == "comment" {
			t.Errorf("a tick in a comment body read as a new comment: %+v", ev)
		}
	}
	// a line that is gone is refused, never guessed
	if _, err := writeCheck(p, 3, "- [ ] buy bread", true, "Bouke"); err == nil {
		t.Error("ticking a line that is not in the file should fail")
	}
}
