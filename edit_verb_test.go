package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWriteEditKeepsTitleAndMarkers(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "t.md")
	src := "# T\n\n- [ ] Me (2026-09-01 10:00:00): **Mine** the original text <!--thread--> <!--seen:Bob-->\n\n  - Bob (2026-09-01 10:01:00): a reply\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := writeEdit(writeArgs{file: p, sel: "10:00:00", as: "Me", text: "**Mine** the corrected text"}, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	s := string(got)
	t.Logf("after edit:\n%s", s)
	for _, want := range []string{"the corrected text", "<!--thread-->", "<!--seen:Bob-->", "Bob (2026-09-01 10:01:00): a reply", "- [ ] Me (2026-09-01 10:00:00):"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(s, "the original text") {
		t.Errorf("old body survived")
	}
}

// the CLI's body edit keeps a root's title unless the new text brings one
func TestWriteEditKeepsRootTitleForCLI(t *testing.T) {
	src := "# T\n\n- [ ] Agent (2026-09-01 10:00:00): **Plan** <!--thread-->\n  first draft\n\n  - Bob (2026-09-01 10:01:00): a reply <!--seen:Agent-->\n"
	for _, c := range []struct{ name, text, title, want, gone string }{
		{"kept", "second draft", "", "**Plan** <!--thread-->\n  second draft", "first draft"},
		{"own title", "**New plan** second draft", "", "**New plan**", "**Plan**"},
		{"-title", "second draft", "Renamed", "**Renamed** <!--thread-->\n  second draft", "**Plan**"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "t.md")
			if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			a := writeArgs{file: p, sel: "10:00:00", as: "Agent", text: c.text, title: c.title, keepTitle: true}
			if _, err := writeEdit(a, nil); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(p)
			s := string(got)
			if !strings.Contains(s, c.want) || strings.Contains(s, c.gone) {
				t.Errorf("want %q and not %q, got:\n%s", c.want, c.gone, s)
			}
			if !strings.Contains(s, "Bob (2026-09-01 10:01:00): a reply <!--seen:Agent-->") {
				t.Errorf("the reply under it changed:\n%s", s)
			}
		})
	}
}

// remark edit -as rewrites your own reply, and refuses someone else's
func TestEditCLIBody(t *testing.T) {
	exe := "./remark"
	if runtime.GOOS == "windows" {
		exe = "./remark.exe"
	}
	if _, err := os.Stat(exe); err != nil {
		t.Skip("no built binary next to the package — run task build first")
	}
	abs, _ := filepath.Abs(exe)
	dir := t.TempDir()
	p := filepath.Join(dir, "talk.md")
	doc := "# T\n\n- [ ] Bouke (2026-09-11 09:00:00): **Ask** <!--thread-->\n  a question\n\n" +
		"  - Agent (2026-09-11 09:05:00): an answer with a typo <!--seen:Bouke-->\n"
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command(abs, append([]string{"edit", p}, args...)...)
		cmd.Env = append(os.Environ(), "APPDATA="+dir, "LOCALAPPDATA="+dir, "XDG_CONFIG_HOME="+dir, "HOME="+dir, "USERPROFILE="+dir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("2026-09-11 09:05:00", "-as", "Agent", "-text", "an answer, corrected"); err != nil {
		t.Fatalf("edit failed: %v %s", err, out)
	}
	got, _ := os.ReadFile(p)
	if !strings.Contains(string(got), "  - Agent (2026-09-11 09:05:00): an answer, corrected <!--seen:Bouke-->") {
		t.Errorf("the reply was not rewritten in place:\n%s", got)
	}
	if out, err := run("2026-09-11 09:00:00", "-as", "Agent", "-text", "not mine"); err == nil {
		t.Errorf("editing someone else's comment should be refused: %s", out)
	}
	if out, err := run("2026-09-11 09:05:00", "-text", "no name"); err == nil {
		t.Errorf("a body edit without -as should be refused: %s", out)
	}
}

// a comment whose text resumes below an interjection: the parser gives the
// resumed text back to it, and an edit replaces that text instead of
// leaving it behind under the last reply
const interjectedDoc = "# T\n\n- [ ] Bouke (2026-10-15 10:00:00): **Ask** <!--thread-->\n  a question\n\n" +
	"  - Claude (2026-10-15 11:01:06): first paragraph\n\n" +
	"    second paragraph\n\n" +
	"    - Bouke (2026-10-15 11:02:30): an interjection\n\n" +
	"      - BugGI (2026-10-15 11:06:49): a reply to it\n\n" +
	"    fourth paragraph\n\n" +
	"    closing question?\n\n" +
	"  - Bouke (2026-10-15 11:10:00): a later sibling\n"

func TestParseResumedTextBelongsToParent(t *testing.T) {
	lines, _, all := readParse(interjectedDoc)
	by := map[string]*readNode{}
	for _, n := range all {
		by[n.time] = n
	}
	bug := readNodeBody(lines, by["2026-10-15 11:06:49"])
	if strings.Contains(bug, "fourth paragraph") {
		t.Errorf("the last reply swallowed its grandparent's text: %q", bug)
	}
	cl := readNodeBody(lines, by["2026-10-15 11:01:06"])
	for _, want := range []string{"first paragraph", "second paragraph", "fourth paragraph", "closing question?"} {
		if !strings.Contains(cl, want) {
			t.Errorf("the comment's body lacks %q: %q", want, cl)
		}
	}
	if got := len(by["2026-10-15 11:01:06"].tails); got != 1 {
		t.Errorf("want one resumed span, got %d", got)
	}
}

func TestWriteEditReplacesResumedText(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.md")
	if err := os.WriteFile(p, []byte(interjectedDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	text := "first paragraph\n\nsecond paragraph\n\nfourth paragraph\n\nclosing question?"
	if _, err := writeEdit(writeArgs{file: p, sel: "11:01:06", as: "Claude", text: text, keepTitle: true}, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	s := string(got)
	if c := strings.Count(s, "fourth paragraph"); c != 1 {
		t.Errorf("the resumed text appears %d times:\n%s", c, s)
	}
	order := []string{"first paragraph", "closing question?", "Bouke (2026-10-15 11:02:30)", "BugGI (2026-10-15 11:06:49)", "Bouke (2026-10-15 11:10:00)"}
	at := -1
	for _, w := range order {
		i := strings.Index(s, w)
		if i <= at {
			t.Fatalf("%q out of order:\n%s", w, s)
		}
		at = i
	}
}
