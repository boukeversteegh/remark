package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Every plain event line names its comment's stamp after the author, so a
// worker can mark it read and answer it without looking the id up. Two
// unread comments: both lines carry their own stamp, not only the first.
func TestMonitorPlainLinesCarryStamp(t *testing.T) {
	exe := "./remark"
	if runtime.GOOS == "windows" {
		exe = "./remark.exe"
	}
	if _, err := os.Stat(exe); err != nil {
		t.Skip("no built binary next to the package — run task build first")
	}
	dir := t.TempDir()
	doc := filepath.Join(dir, "talk.md")
	seed := "# Talk\n\n" +
		"- [ ] Bouke (2026-10-29 15:30:00): **Root** <!--thread--> <!--seen:Tester-->\n  the opening\n\n" +
		"  - Bouke (2026-10-29 15:34:18): first unread.\n\n" +
		"  - Bouke (2026-10-29 15:35:02): second unread.\n"
	if err := os.WriteFile(doc, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "monitor", "-stdout", "-as", "Tester", "-interval", "100ms", doc)
	cfg := filepath.Join(dir, "cfg")
	cmd.Env = append(os.Environ(),
		"APPDATA="+cfg, "LOCALAPPDATA="+cfg, "XDG_CONFIG_HOME="+cfg, "HOME="+dir, "USERPROFILE="+dir)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "💬") {
				lines <- l
			}
		}
	}()
	var got []string
	for len(got) < 2 {
		select {
		case l := <-lines:
			got = append(got, l)
		case <-time.After(20 * time.Second):
			t.Fatalf("only %d of 2 event lines arrived: %q", len(got), got)
		}
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{"Bouke (2026-10-29 15:34:18): first unread.", "Bouke (2026-10-29 15:35:02): second unread."} {
		if !strings.Contains(all, want) {
			t.Errorf("no event line carries %q:\n%s", want, all)
		}
	}
}
