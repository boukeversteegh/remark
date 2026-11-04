package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Keep messages below Windows' command-line limit, including UTF-16 overhead.
const monQueueLimit = 12000

type monCodexQueue struct {
	thread string
	path   string
	run    func(context.Context, string, ...string) ([]byte, error)
}

func monCodexThread(thread string, stdout bool) string {
	if stdout {
		return ""
	}
	return strings.TrimSpace(thread)
}

func monNewCodexQueue(thread string) (*monCodexQueue, error) {
	path, err := exec.LookPath("codex")
	if err != nil {
		return nil, fmt.Errorf("CODEX_THREAD_ID is set but codex was not found on PATH; install/make codex available or use -stdout: %w", err)
	}
	// npm installs a .cmd shim on Windows. Invoke its JS entrypoint directly,
	// without a shell: document text must never become shell syntax.
	var prefix []string
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(path), ".cmd") {
		entry := filepath.Join(filepath.Dir(path), "node_modules", "@openai", "codex", "bin", "codex.js")
		if _, err := os.Stat(entry); err != nil {
			return nil, fmt.Errorf("cannot invoke codex shim %s safely; put codex.exe on PATH or use -stdout: %w", path, err)
		}
		node := filepath.Join(filepath.Dir(path), "node.exe")
		if _, err := os.Stat(node); err != nil {
			node, err = exec.LookPath("node")
			if err != nil {
				return nil, fmt.Errorf("codex npm shim requires node: %w", err)
			}
		}
		path, prefix = node, []string{entry}
	}
	return &monCodexQueue{thread: thread, path: path, run: func(ctx context.Context, path string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, path, append(prefix, args...)...)
		// A CLI launcher may spawn a child that inherits the output pipes.
		// Bound pipe drainage as well as the direct process lifetime.
		cmd.WaitDelay = time.Second
		monHideCommand(cmd)
		return cmd.CombinedOutput()
	}}, nil
}

func (q *monCodexQueue) send(lines []string) error {
	const header = "Remark monitor events (NDJSON). Handle comments IN REMARK using the existing conventions; no duplicate assistant-chat answer. Do not reply to this notification itself.\n"
	for len(lines) > 0 {
		n, size := 0, len(header)
		for n < len(lines) && size+len(lines[n])+1 <= monQueueLimit {
			size += len(lines[n]) + 1
			n++
		}
		if n == 0 {
			return fmt.Errorf("event exceeds the %d-byte Codex queue message limit", monQueueLimit)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		out, err := q.run(ctx, q.path, "queue", "--thread", q.thread, "--message", header+strings.Join(lines[:n], "\n"))
		ctxErr := ctx.Err()
		cancel()
		if err != nil {
			return fmt.Errorf("codex queue --thread %s failed (acceptance unconfirmed; not retried): %w (%v): %s", q.thread, err, ctxErr, strings.TrimSpace(string(out)))
		}
		lines = lines[n:]
	}
	return nil
}
