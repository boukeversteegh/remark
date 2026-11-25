package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Imports can preserve historical wall time. The caller keeps the original
// offset/precision separately: Remark's visible timestamp has seconds and no
// timezone. Collision handling is the same as an ordinary composer write.
func writeRequestedTime(s string) (time.Time, error) {
	if s == "" {
		return time.Now(), nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("-time must be RFC3339 or YYYY-MM-DD HH:MM:SS")
}

func readSeenTargets(r io.Reader) ([]string, error) {
	data, err := io.ReadAll(io.LimitReader(r, 65537))
	if err != nil {
		return nil, err
	}
	if len(data) > 65536 {
		return nil, fmt.Errorf("target JSON exceeds 64 KiB")
	}
	var targets []string
	if err = json.Unmarshal(data, &targets); err != nil {
		return nil, fmt.Errorf("targets must be a JSON array of selectors: %w", err)
	}
	if len(targets) == 0 || len(targets) > 1000 {
		return nil, fmt.Errorf("provide 1 to 1000 exact targets")
	}
	return targets, nil
}

func writeSeenTargets(a writeArgs, targets []string, on bool) (map[string]any, error) {
	if len(targets) == 0 || len(targets) > 1000 {
		return nil, fmt.Errorf("provide 1 to 1000 exact targets")
	}
	if a.as == "" || strings.ContainsAny(a.as, ",\r\n<>") {
		return nil, fmt.Errorf("reader name cannot be empty or contain commas, newlines or angle brackets")
	}
	var newHash string
	err := writeWithRetryErr(a.file, func(content string) (string, error) {
		lines, _, all := readParse(content)
		selected := map[*readNode]bool{}
		// Resolve and validate every target before touching any line. Selection
		// never expands to descendants; arrivals outside this observed set stay
		// unread. A failed batch leaves every marker unchanged.
		for _, sel := range targets {
			hits := readSelect(all, sel)
			if len(hits) != 1 {
				return "", fmt.Errorf("%q matches %d comments; use an exact selector", sel, len(hits))
			}
			n := hits[0]
			if n.author == a.as {
				return "", fmt.Errorf("that comment is your own — read-markers are for others' comments")
			}
			selected[n] = true
		}
		for n := range selected {
			if on {
				lines[n.start] = writeAddSeen(lines[n.start], a.as)
			} else {
				lines[n.start] = writeDropSeen(lines[n.start], a.as)
			}
		}
		out := strings.Join(lines, "\n")
		// Preserve a consistently CRLF document; mixed documents follow the
		// existing CLI's normalized LF write convention.
		if strings.Contains(content, "\r\n") && !strings.Contains(strings.ReplaceAll(content, "\r\n", ""), "\n") {
			out = strings.ReplaceAll(out, "\n", "\r\n")
		}
		if strings.HasPrefix(content, "\ufeff") {
			out = "\ufeff" + out
		}
		newHash = hashBytes([]byte(out))
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"ok": true, "file": a.file, "targets": targets, "as": a.as, "on": on, "file_hash": newHash}
	if len(targets) == 1 {
		out["target"] = targets[0]
	}
	return out, nil
}

func runResolve(args []string) {
	a := writeParseArgs(args)
	if a.file == "" || a.sel == "" || a.as == "" {
		fmt.Fprintln(os.Stderr, "usage: remark resolve FILE SELECTOR -as AUTHOR [-off] [-json]")
		os.Exit(2)
	}
	out, err := writeResolve(a, !a.seenOff)
	if err != nil {
		fmt.Fprintln(os.Stderr, "remark resolve:", err)
		os.Exit(1)
	}
	if a.asJSON {
		writeJSONOut(out)
		return
	}
	fmt.Printf("set %s resolved=%t\n", a.sel, !a.seenOff)
}

// Like the desktop author-owned resolution control, this changes only the
// item's checkbox. CLI names express intent; service adapters authenticate.
func writeResolve(a writeArgs, on bool) (map[string]any, error) {
	var newHash string
	err := writeWithRetryErr(a.file, func(content string) (string, error) {
		lines, _, all := readParse(content)
		hits := readSelect(all, a.sel)
		if len(hits) != 1 {
			return "", fmt.Errorf("%q matches %d comments; use an exact selector", a.sel, len(hits))
		}
		n := hits[0]
		if n.author != a.as || a.as == "" {
			return "", fmt.Errorf("only the comment's author can change its resolution")
		}
		if !n.resolvable {
			return "", fmt.Errorf("comment has no resolution checkbox")
		}
		match := monItemRe.FindStringSubmatch(lines[n.start])
		if match == nil {
			return "", fmt.Errorf("checkbox source changed")
		}
		state := " "
		if on {
			state = "x"
		}
		lines[n.start] = match[1] + "- [" + state + "] " + match[3]
		out := strings.Join(lines, "\n")
		if strings.Contains(content, "\r\n") && !strings.Contains(strings.ReplaceAll(content, "\r\n", ""), "\n") {
			out = strings.ReplaceAll(out, "\n", "\r\n")
		}
		if strings.HasPrefix(content, "\ufeff") {
			out = "\ufeff" + out
		}
		newHash = hashBytes([]byte(out))
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "file": a.file, "target": a.sel, "as": a.as, "resolved": on, "file_hash": newHash}, nil
}
