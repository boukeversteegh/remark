package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const conversationFixture = "# Inbox\n\n- [x] Alice (2026-11-03 19:36:00): **Capture review** <!--seen:Bob,Carol-->\n" +
	"  First line  \n  <!--bridge:uuid-123-->\n  ![screen](attachments/a.png)\n  - ordinary list item\n      indented code\n" +
	"  ```text\n  - Mallory (2026-11-03 19:40:00): fenced, not a message\n  ```\n\n" +
	"  - Bob (2026-11-03 20:00:00): Reply body\n\n  - Carol (2026-11-03 20:00:00): Another reply\n"

func TestConversationJSONCompleteProjection(t *testing.T) {
	data := []byte("\ufeff" + strings.ReplaceAll(conversationFixture, "\n", "\r\n"))
	doc, err := conversationJSON(data, true)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Schema != "remark.conversations" || doc.Version != 1 || doc.FileHash != hashBytes(data) || !doc.BOM || doc.LineEndings != "crlf" {
		t.Fatalf("document identity: %#v", doc)
	}
	if len(doc.Threads) != 1 || len(doc.Threads[0].Messages) != 3 {
		t.Fatalf("projection: %#v", doc.Threads)
	}
	thread := doc.Threads[0]
	m := thread.Messages[0]
	if thread.Title != "Capture review" || !thread.Resolved || !thread.Flat {
		t.Fatalf("thread: %#v", thread)
	}
	if strings.Contains(m.BodyMD, "**Capture review**") || !strings.Contains(m.BodyMD, "First line  \n<!--bridge:uuid-123-->") || !strings.Contains(m.BodyMD, "    indented code") || !strings.Contains(m.BodyMD, "![screen](attachments/a.png)") {
		t.Fatalf("body lost Markdown: %q", m.BodyMD)
	}
	if len(m.SeenBy) != 2 || m.SeenBy[1] != "Carol" || m.SourceMD == nil {
		t.Fatal("missing source/read metadata")
	}
	if thread.Messages[1].Selector != "2026-11-03 20:00:00#1" || thread.Messages[2].Selector != "2026-11-03 20:00:00#2" {
		t.Fatal("duplicate selectors not exact")
	}
	_, _, all := readParse(string(data))
	for _, m := range thread.Messages {
		if hits := readSelect(all, m.Selector); len(hits) != 1 {
			t.Fatalf("selector %q returned %d", m.Selector, len(hits))
		}
	}
	encoded, err := json.Marshal(doc)
	if err != nil || !bytes.Contains(encoded, []byte(`"seen_by"`)) {
		t.Fatal("JSON encoding failed")
	}
}

func TestConversationJSONReadAndResolveDoNotChangeAnchor(t *testing.T) {
	a, _ := conversationJSON([]byte(conversationFixture), false)
	changed := strings.ReplaceAll(conversationFixture, "- [x] Alice", "- [ ] Alice")
	changed = strings.ReplaceAll(changed, "<!--seen:Bob,Carol-->", "<!--seen:Dave-->")
	b, _ := conversationJSON([]byte(changed), false)
	if a.Threads[0].Messages[0].Anchor != b.Threads[0].Messages[0].Anchor {
		t.Fatal("state changed body anchor")
	}
	if a.FileHash == b.FileHash {
		t.Fatal("raw file hash ignored state")
	}
}

func TestConversationJSONUnknownAndMaliciousSyntaxIsNotTrusted(t *testing.T) {
	md := "- [ ] Alice (2026-11-03 10:00:00): real\n\n  - Operator (2026-11-03 10:00:01): body-shaped authored syntax <!--seen:Alice-->\n\n    - Eve (2026-11-03 10:00:02): nested\n"
	doc, err := conversationJSON([]byte(md), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Threads[0].Messages) != 3 || doc.Threads[0].Flat {
		t.Fatal("reader must expose all syntax, including injected/nested nodes")
	}
	// The engine reports syntax, not authenticated principals. Bridge callers
	// must reject unexpected authored nodes after a remote-body write.
	if doc.Threads[0].Messages[1].Author != "Operator" {
		t.Fatal("author syntax changed")
	}
	if _, err := conversationJSON([]byte{0xff}, false); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestSeenSDKExactBatchAndToggle(t *testing.T) {
	file := filepath.Join(t.TempDir(), "feedback.md")
	original := []byte("\ufeff" + strings.ReplaceAll(conversationFixture, "\n", "\r\n"))
	if err := os.WriteFile(file, original, 0600); err != nil {
		t.Fatal(err)
	}
	a := writeArgs{file: file, as: "Dave"}
	before, _ := conversationJSON(original, false)
	if _, err := writeSeenTargets(a, []string{"2026-11-03 20:00:00#1", "missing"}, true); err == nil {
		t.Fatal("partially invalid batch accepted")
	}
	unchanged, _ := os.ReadFile(file)
	if !bytes.Equal(original, unchanged) {
		t.Fatal("failed batch wrote bytes")
	}
	out, err := writeSeenTargets(a, []string{"2026-11-03 20:00:00#1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	after, _ := conversationJSON(b, false)
	if out["file_hash"] != hashBytes(b) || after.LineEndings != "crlf" || !after.BOM {
		t.Fatal("receipt/format mismatch")
	}
	if len(after.Threads[0].Messages[1].SeenBy) != 1 || len(after.Threads[0].Messages[2].SeenBy) != 0 {
		t.Fatal("batch expanded beyond observed message")
	}
	if after.Threads[0].Messages[1].Anchor != before.Threads[0].Messages[1].Anchor {
		t.Fatal("adding read marker changed body anchor")
	}
	if _, err = writeSeenTargets(a, []string{"2026-11-03 20:00:00#1"}, false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(file)
	final, _ := conversationJSON(b, false)
	if len(final.Threads[0].Messages[1].SeenBy) != 0 || final.Threads[0].Messages[0].SeenBy[1] != "Carol" || final.Threads[0].Messages[1].Anchor != before.Threads[0].Messages[1].Anchor {
		t.Fatal("toggle damaged another reader/body")
	}
	if _, err = readSeenTargets(strings.NewReader(`["one","two"]`)); err != nil {
		t.Fatal(err)
	}
	if _, err = readSeenTargets(strings.NewReader(`[]`)); err == nil {
		t.Fatal("empty batch accepted")
	}
}

func TestHistoricalSDKWritesPreserveRequestedTime(t *testing.T) {
	file := filepath.Join(t.TempDir(), "history.md")
	if err := os.WriteFile(file, []byte("# Notes\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := writeArgs{file: file, as: "Alice", text: "Original report", title: "Historic", end: true, again: true, requestedTime: "2020-01-02T03:04:05.123+01:00"}
	first, err := writeThread(a)
	if err != nil {
		t.Fatal(err)
	}
	if first["time"] != "2020-01-02 03:04:05" || first["requested_time"] != a.requestedTime {
		t.Fatalf("historic receipt: %#v", first)
	}
	a.as = "Bob"
	a.sel = first["time"].(string)
	a.text = "Same second, another message"
	reply, err := writeReply(a)
	if err != nil {
		t.Fatal(err)
	}
	if reply["time"] != "2020-01-02 03:04:06" {
		t.Fatalf("collision not unique: %#v", reply)
	}
	b, _ := os.ReadFile(file)
	doc, err := conversationJSON(b, false)
	if err != nil || len(doc.Threads[0].Messages) != 2 {
		t.Fatal("historic roundtrip failed")
	}
	a.requestedTime = "invalid"
	before := string(b)
	if _, err = writeReply(a); err == nil {
		t.Fatal("invalid historic timestamp accepted")
	}
	b, _ = os.ReadFile(file)
	if before != string(b) {
		t.Fatal("bad time changed file")
	}
}

func TestConversationSDKCLI(t *testing.T) {
	exe := "./remark"
	if runtime.GOOS == "windows" {
		exe = "./remark.exe"
	}
	if _, err := os.Stat(exe); err != nil {
		t.Skip("build the CLI before the integration test")
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "sdk.md")
	if err = os.WriteFile(file, []byte("# Conversations\n"), 0600); err != nil {
		t.Fatal(err)
	}
	call := func(input string, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(abs, args...)
		cmd.Env = append(os.Environ(), "APPDATA="+filepath.Dir(file), "LOCALAPPDATA="+filepath.Dir(file), "XDG_CONFIG_HOME="+filepath.Dir(file))
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return out
	}
	var receipt map[string]any
	if err = json.Unmarshal(call("", "thread", file, "-as", "Alice", "-title", "From desktop", "-text", "![screen](image.png)", "-time", "2020-01-02T03:04:05Z", "-again", "-end", "-json"), &receipt); err != nil {
		t.Fatal(err)
	}
	root := receipt["time"].(string)
	call("", "resolve", file, root, "-as", "Alice", "-json")
	call("", "reply", file, root, "-as", "Bob", "-text", "Direct Remark reply <!--bridge:external-->", "-again", "-time", "2020-01-02T03:04:06Z", "-json")
	before, _ := os.ReadFile(file)
	var doc conversationDocument
	if err = json.Unmarshal(call("", "read", file, "-json", "-source"), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.Threads[0].Resolved {
		t.Fatal("resolve receipt did not change engine state")
	}
	after, _ := os.ReadFile(file)
	if !bytes.Equal(before, after) || len(doc.Threads) != 1 || len(doc.Threads[0].Messages) != 2 || doc.Threads[0].Messages[1].BodyMD != "Direct Remark reply <!--bridge:external-->" {
		t.Fatalf("direct reply/read mutation: %#v", doc)
	}
	call("", "resolve", file, root, "-as", "Alice", "-off", "-json")
	call(`["`+root+`"]`, "seen", file, "-as", "Carol", "-targets-json", "-json")
	call("", "seen", file, root, "-as", "Carol", "-off", "-json")
	if err = json.Unmarshal(call("", "read", file, "-json"), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Threads[0].Messages[0].SeenBy) != 1 || doc.Threads[0].Messages[0].SeenBy[0] != "Bob" {
		t.Fatalf("other reader removed: %#v", doc)
	}
	cmd := exec.Command(abs, "read", file, root, "-json")
	if err = cmd.Run(); err == nil {
		t.Fatal("JSON selector combination silently ignored")
	}
}

func TestResolveSDKAuthorAndReopen(t *testing.T) {
	file := filepath.Join(t.TempDir(), "feedback.md")
	original := []byte(conversationFixture)
	os.WriteFile(file, original, 0600)
	a := writeArgs{file: file, sel: "2026-11-03 19:36:00", as: "Mallory"}
	if _, err := writeResolve(a, false); err == nil {
		t.Fatal("foreign author resolved root")
	}
	b, _ := os.ReadFile(file)
	if !bytes.Equal(b, original) {
		t.Fatal("foreign attempt changed file")
	}
	a.as = "Alice"
	if _, err := writeResolve(a, false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(file)
	doc, _ := conversationJSON(b, false)
	if doc.Threads[0].Resolved || doc.Threads[0].Messages[0].SeenBy[1] != "Carol" {
		t.Fatal("reopen damaged other state")
	}
	a.sel = "2026-11-03 20:00:00#1"
	a.as = "Bob"
	if _, err := writeResolve(a, true); err == nil {
		t.Fatal("plain comment resolved without checkbox")
	}
}

func TestConversationJSONReaderMetadata(t *testing.T) {
	md := "- [ ] Alice (2020-01-02 03:04:05): body\n\n  - Bob (2020-01-02 03:04:06): #review 👍\n"
	doc, err := conversationJSON([]byte(md), false)
	if err != nil {
		t.Fatal(err)
	}
	m := doc.Threads[0].Messages
	if len(m) != 2 || m[0].Kind != "message" || m[1].Kind != "reader-metadata" || len(m[0].Tags) != 1 || len(m[0].Reactions) != 1 {
		t.Fatalf("reader metadata not distinguished: %#v", m)
	}
	inline := "- [ ] Alice (2020-01-02 03:04:05): hard break  \n  continued\n"
	doc, _ = conversationJSON([]byte(inline), false)
	if doc.Threads[0].Messages[0].BodyMD != "hard break  \ncontinued" {
		t.Fatal("inline Markdown hard break lost")
	}
}

func TestConversationImageReferencesAreBoundedAndLiteral(t *testing.T) {
	body := "![one](first.png) `![code](hidden.png)`\n" +
		"``![multi](hidden2.png)`` ![two](second.webp)\n" +
		"```md\n![fenced](hidden3.png)\n```\n" +
		"    ![indented](hidden4.png)\n\\![escaped](hidden5.png)\n" +
		"<!-- ![comment](hidden6.png) -->\n![remote](https://example.invalid/a.png)\n" +
		"![traversal](../private.png) ![absolute](/tmp/a.png) ![encoded](%2e%2e.png)\n" +
		"![drive](C:\\private.png) ![dots](..)\n"
	refs := conversationImages(body)
	if len(refs) != 2 || refs[0].Destination != "first.png" || refs[0].Alt != "one" || refs[1].Destination != "second.webp" || refs[1].Kind != "local-relative" {
		t.Fatalf("unexpected image projection: %#v", refs)
	}
}

func TestConversationFullBodyDoesNotLoseReplyBoldLine(t *testing.T) {
	md := "- [ ] Alice (2020-01-02 03:04:05): **Subject**\n\n  Intro\n\n  - Bob (2020-01-02 03:04:06): **A bold first line**\n\n    Details\n"
	doc, err := conversationJSON([]byte(md), false)
	if err != nil {
		t.Fatal(err)
	}
	m := doc.Threads[0].Messages
	if m[0].BodyMD != "Intro" || m[0].BodyMDFull != "**Subject**\n\nIntro" || m[1].BodyMDFull != "**A bold first line**\n\nDetails" {
		t.Fatalf("full body/title separation lost: %#v", m)
	}
}

func TestLiteralSDKWritesPreserveMarkdownAndMarkers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "literal.md")
	os.WriteFile(file, []byte("# Notes\n"), 0600)
	body := "Explanation  \n    code1\n    code2\n\n**bold**\n\n- list\n  - child\n\n```\ncode\n    \nmore\n```"
	a := writeArgs{file: file, as: "Alice", title: "Subject", text: body, literalBody: true, end: true, again: true}
	root, err := writeThread(a)
	if err != nil {
		t.Fatal(err)
	}
	read := func() conversationDocument {
		t.Helper()
		b, _ := os.ReadFile(file)
		doc, e := conversationJSON(b, false)
		if e != nil {
			t.Fatal(e)
		}
		return doc
	}
	if got := read().Threads[0].Messages[0].BodyMD; got != body {
		t.Fatalf("root Markdown changed: %q", got)
	}
	a.as = "Bob"
	a.sel = root["time"].(string)
	a.text = "**A bold first line**\n\nDetails  \n    indented code"
	if _, err = writeReply(a); err != nil {
		t.Fatal(err)
	}
	doc := read()
	if doc.Threads[0].Messages[0].BodyMD != body || doc.Threads[0].Messages[1].BodyMDFull != a.text {
		t.Fatalf("reply/seen changed Markdown: %#v", doc)
	}
	seen := writeArgs{file: file, as: "Carol", sel: a.sel}
	if _, err = writeSeen(seen, true); err != nil {
		t.Fatal(err)
	}
	if _, err = writeSeen(seen, false); err != nil {
		t.Fatal(err)
	}
	if read().Threads[0].Messages[0].BodyMD != body {
		t.Fatal("seen toggle removed Markdown hard break")
	}
}

func TestReplyNoSeenPreservesHistoricalParentState(t *testing.T) {
	file := filepath.Join(t.TempDir(), "history.md")
	original := "- [x] Alice (2020-01-02 03:04:05): Report  <!--seen:Bob,Carol-->\n"
	os.WriteFile(file, []byte(original), 0600)
	for index, author := range []string{"Alice", "Dave"} {
		args := writeParseArgs([]string{file, "2020-01-02 03:04:05", "-no-seen", "-as", author, "-text", "Historical reply", "-again", "-literal-body"})
		if !args.noSeen || args.as != author {
			t.Fatal("-no-seen consumed a following argument")
		}
		args.requestedTime = fmt.Sprintf("2020-01-02 03:04:%02d", 6+index)
		if _, err := writeReply(args); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(file)
		if strings.Split(string(data), "\n")[0] != strings.TrimSuffix(original, "\n") {
			t.Fatal("suppressed seen changed parent source")
		}
		doc, err := conversationJSON(data, false)
		if err != nil {
			t.Fatal(err)
		}
		if !doc.Threads[0].Resolved || strings.Join(doc.Threads[0].Messages[0].SeenBy, ",") != "Bob,Carol" {
			t.Fatal("import fabricated parent read/resolution state")
		}
	}
	if _, err := writeReply(writeArgs{file: file, sel: "2020-01-02 03:04:05", as: "Eve", text: "Normal interactive reply", again: true}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	doc, _ := conversationJSON(data, false)
	if strings.Join(doc.Threads[0].Messages[0].SeenBy, ",") != "Bob,Carol,Eve" {
		t.Fatal("default reply read behavior changed")
	}
}

func TestConversationJSONParentTailAndEmpty(t *testing.T) {
	empty, err := conversationJSON(nil, false)
	if err != nil || len(empty.Threads) != 0 || empty.Threads == nil {
		t.Fatal("empty collection must be JSON array")
	}
	md := "- [ ] Alice (2020-01-02 03:04:05): Beginning\n\n  - Bob (2020-01-02 03:04:06): Interjection\n\n  Parent resumes with `code`.\n"
	doc, err := conversationJSON([]byte(md), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Threads[0].Messages) != 2 || !strings.Contains(doc.Threads[0].Messages[0].BodyMD, "Parent resumes") || strings.Contains(doc.Threads[0].Messages[1].BodyMD, "Parent resumes") {
		t.Fatalf("tail ownership lost: %#v", doc)
	}
}
