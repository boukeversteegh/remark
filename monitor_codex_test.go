package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A real executable on PATH, so the integration test covers argument passing
// without contacting Codex or sending developer/test events to a real chat.
func init() {
	if os.Getenv("REMARK_QUEUE_HELPER") != "1" || len(os.Args) < 2 || os.Args[1] != "queue" {
		return
	}
	b, _ := json.Marshal(os.Args[1:])
	f, err := os.OpenFile(os.Getenv("REMARK_QUEUE_CAPTURE"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(3)
	}
	f.Write(append(b, '\n'))
	f.Close()
	if os.Getenv("REMARK_QUEUE_FAIL") == "1" {
		fmt.Fprintln(os.Stderr, "test queue unavailable")
		os.Exit(7)
	}
	os.Exit(0)
}

func TestMonCodexSelection(t *testing.T) {
	for _, c := range []struct {
		thread string
		stdout bool
		want   string
	}{{"", false, ""}, {" \n", false, ""}, {" thread-id ", false, "thread-id"}, {"thread-id", true, ""}} {
		if got := monCodexThread(c.thread, c.stdout); got != c.want {
			t.Errorf("selection = %q, want %q", got, c.want)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := monNewCodexQueue("thread"); err == nil || !strings.Contains(err.Error(), "-stdout") {
		t.Fatalf("missing CLI should explain opt-out: %v", err)
	}
}

func TestMonCodexBatchArgumentsAndFailure(t *testing.T) {
	thread := "test-thread"
	lines := []string{`{"text":"$(touch nope); & | ' \" 👋"}`, strings.Repeat("x", 6000), strings.Repeat("y", 6000)}
	var messages []string
	q := &monCodexQueue{thread: thread, path: "codex", run: func(ctx context.Context, path string, args ...string) ([]byte, error) {
		if path != "codex" || len(args) != 5 || args[0] != "queue" || args[1] != "--thread" || args[2] != thread || args[3] != "--message" {
			t.Fatalf("unexpected invocation: %s %q", path, args)
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("queue needs a bounded timeout")
		}
		if len(args[4]) > monQueueLimit {
			t.Fatal("oversized queue message")
		}
		messages = append(messages, args[4])
		return nil, nil
	}}
	if err := q.send(lines); err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || !strings.Contains(messages[0], lines[0]+"\n"+lines[1]) || !strings.Contains(messages[1], lines[2]) {
		t.Fatalf("events were lost or not batched: %d messages", len(messages))
	}
	calls := 0
	q.run = func(context.Context, string, ...string) ([]byte, error) {
		calls++
		return []byte("queue unavailable"), fmt.Errorf("exit status 7")
	}
	if err := q.send(lines); err == nil || !strings.Contains(err.Error(), "queue unavailable") || !strings.Contains(err.Error(), "not retried") || calls != 1 {
		t.Fatalf("failure must be visible without retrying: calls=%d err=%v", calls, err)
	}
	if err := q.send([]string{strings.Repeat("z", monQueueLimit)}); err == nil || calls != 1 {
		t.Fatal("oversized single event must fail without spawning Codex")
	}
}

func TestMonitorAutoCodexQueue(t *testing.T) {
	exe := "./remark"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if _, err := os.Stat(exe); err != nil {
		t.Skip("build remark first")
	}
	dir := t.TempDir()
	helper, _ := os.Executable()
	b, err := os.ReadFile(helper)
	if err != nil {
		t.Fatal(err)
	}
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o700); err != nil {
		t.Fatal(err)
	}
	doc, capture := filepath.Join(dir, "talk.md"), filepath.Join(dir, "queued.jsonl")
	seed := "# Talk\n\n## Section\n\n- [ ] Human (2026-11-04 09:00:00): **Allowed** <!--thread--> <!--seen:Bot-->\n  opening\n" +
		"  - Human (2026-11-04 09:01:00): first $(nope) & | 👋\n" +
		"  - Human (2026-11-04 09:02:00): second\n" +
		"  - Bot (2026-11-04 09:03:00): own hand edit\n\n" +
		"- [ ] Human (2026-11-04 09:04:00): **Excluded** <!--thread-->\n"
	if err := os.WriteFile(doc, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	if scope := monThreadScope(monParse(seed), []string{"Allowed"}, false, "Bot"); !scope["2026-11-04 09:00:00"] {
		t.Fatalf("test fixture has no selected thread: %+v; items: %+v", scope, monParse(seed))
	}
	cfg := filepath.Join(dir, "cfg")
	env := append(os.Environ(), "PATH="+dir, "CODEX_THREAD_ID=test-thread", "REMARK_QUEUE_HELPER=1", "REMARK_QUEUE_CAPTURE="+capture,
		"APPDATA="+cfg, "LOCALAPPDATA="+cfg, "XDG_CONFIG_HOME="+cfg, "HOME="+dir, "USERPROFILE="+dir)
	start := func(fail bool) *exec.Cmd {
		cmd := exec.Command(exe, "monitor", doc, "-as", "Bot", "-thread", "Allowed", "-interval", "50ms")
		cmd.Env = append(env, fmt.Sprintf("REMARK_QUEUE_FAIL=%d", map[bool]int{true: 1, false: 0}[fail]))
		log, err := os.Create(filepath.Join(dir, fmt.Sprintf("monitor-%v.log", fail)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { log.Close() })
		cmd.Stderr = log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		return cmd
	}
	failed := start(true)
	done := make(chan error, 1)
	go func() { done <- failed.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("queue failure must exit nonzero")
		}
	case <-time.After(15 * time.Second):
		b, _ := os.ReadFile(filepath.Join(dir, "monitor-true.log"))
		queued, _ := os.ReadFile(capture)
		t.Fatalf("failed queue did not stop monitor: %s; queued: %s", b, queued)
	}
	start(false) // failed delivery must still be replayed on restart
	readCalls := func() [][]string {
		b, _ := os.ReadFile(capture)
		var calls [][]string
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			var args []string
			if json.Unmarshal([]byte(line), &args) == nil {
				calls = append(calls, args)
			}
		}
		return calls
	}
	deadline := time.Now().Add(15 * time.Second)
	for len(readCalls()) < 2 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	calls := readCalls()
	if len(calls) != 2 {
		t.Fatalf("expected failure then replay, got %d calls", len(calls))
	}
	msg := calls[1][4]
	for _, want := range []string{"test-thread", "queue"} {
		if !strings.Contains(strings.Join(calls[1], " "), want) {
			t.Errorf("missing argument %s", want)
		}
	}
	for _, want := range []string{`first $(nope) \u0026 | 👋`, "second", filepath.ToSlash(doc), `"section":"Section"`, `"root":"2026-11-04 09:00:00"`, "remark seen"} {
		if !strings.Contains(msg, want) {
			t.Errorf("queued context missing %q: %s", want, msg)
		}
	}
	for _, unwanted := range []string{"own hand edit", "Excluded", `"type":"self"`} {
		if strings.Contains(msg, unwanted) {
			t.Errorf("filtered event queued: %s", unwanted)
		}
	}
	// Own comments and read markers must not generate an answering loop.
	seed = strings.Replace(seed, "first $(nope) & | 👋", "first $(nope) & | 👋 <!--seen:Bot-->", 1)
	seed = strings.Replace(seed, "\n\n- [ ] Human", "\n  - Bot (2026-11-04 09:05:00): another own comment\n\n- [ ] Human", 1)
	os.WriteFile(doc, []byte(seed), 0o600)
	time.Sleep(400 * time.Millisecond)
	if got := len(readCalls()); got != 2 {
		t.Fatalf("own act queued a feedback event: %d calls", got)
	}
}
