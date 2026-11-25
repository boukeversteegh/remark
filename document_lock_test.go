package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDocumentLockSerializesAndRetainsReplacedOwner(t *testing.T) {
	file := filepath.Join(t.TempDir(), "messages.md")
	os.WriteFile(file, []byte("# Notes\n"), 0600)
	first, err := acquireDocumentLock(file, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = acquireDocumentLock(file, 40*time.Millisecond); err == nil {
		t.Fatal("held lock was stolen")
	}
	// Explicit manual recovery removes an old owner's unique marker+empty
	// directory. The old process must never delete a replacement owner's file.
	if err = os.Remove(filepath.Join(first.path, "owner-"+first.token+".json")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(first.path); err != nil {
		t.Fatal(err)
	}
	second, err := acquireDocumentLock(file, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err = first.release(); err == nil {
		t.Fatal("old owner pretended to release replacement")
	}
	if _, err = os.Stat(filepath.Join(second.path, "owner-"+second.token+".json")); err != nil {
		t.Fatal("replacement owner was deleted")
	}
	if err = second.release(); err != nil {
		t.Fatal(err)
	}
}

func TestDocumentConcurrentWritersAndHTTPStaleCAS(t *testing.T) {
	file := filepath.Join(t.TempDir(), "messages.md")
	os.WriteFile(file, []byte("# Notes\n"), 0600)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := writeThread(writeArgs{file: file, as: "Alice", text: fmt.Sprintf("message-%d", i), end: true, again: true})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := conversationJSON(b, false)
	if err != nil || len(doc.Threads) != 16 {
		t.Fatalf("lost concurrent writers: %d %v", len(doc.Threads), err)
	}
	// A stale desktop save waits for the same lock, then rejects the old
	// hash instead of replacing a CLI reply committed during the wait.
	lock, err := acquireDocumentLock(file, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(saveReq{Path: file, BaseHash: hashBytes(b), Content: "stale desktop snapshot"})
	recorder := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		handlePostFile(recorder, httptest.NewRequest(http.MethodPost, "/api/file", strings.NewReader(string(payload))))
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("desktop writer bypassed document lock")
	default:
	}
	if err = replaceDocument(file, append(b, []byte("\nFresh external note\n")...), hashBytes(b)); err != nil {
		t.Fatal(err)
	}
	if err = lock.release(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("desktop save did not resume")
	}
	if recorder.Code != http.StatusConflict {
		t.Fatalf("stale HTTP write returned %d: %s", recorder.Code, recorder.Body.String())
	}
	final, _ := os.ReadFile(file)
	if !strings.Contains(string(final), "Fresh external note") || strings.Contains(string(final), "stale desktop snapshot") {
		t.Fatal("desktop CAS erased newer bytes")
	}
}

func TestDocumentLockUnknownStateAndReplacementConflict(t *testing.T) {
	file := filepath.Join(t.TempDir(), "notes.md")
	os.WriteFile(file, []byte("original"), 0600)
	path := file + ".remark-write.lock"
	os.Mkdir(path, 0700)
	os.WriteFile(filepath.Join(path, "unknown"), []byte("preserve"), 0600)
	if _, err := acquireDocumentLock(file, 30*time.Millisecond); err == nil {
		t.Fatal("unknown lock was reclaimed")
	}
	if _, err := os.Stat(filepath.Join(path, "unknown")); err != nil {
		t.Fatal("unknown content removed")
	}
	if err := replaceDocument(file, []byte("candidate"), hashBytes([]byte("stale"))); err != errDocumentChanged {
		t.Fatalf("stale expected hash: %v", err)
	}
	b, _ := os.ReadFile(file)
	if string(b) != "original" {
		t.Fatal("stale replace overwrote file")
	}
}

func TestConcurrentImagesNeverOverwrite(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "notes.md")
	os.WriteFile(doc, []byte("# Notes\n"), 0600)
	type imageResult struct {
		name, content string
		err           error
	}
	results := make(chan imageResult, 16)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			content := fmt.Sprintf("image-bytes-%d", i)
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/image?path="+url.QueryEscape(doc)+"&name=shared.png", strings.NewReader(content))
			handlePostImage(rr, req)
			var out map[string]string
			err := json.Unmarshal(rr.Body.Bytes(), &out)
			if rr.Code != http.StatusOK {
				err = fmt.Errorf("image response %d: %s", rr.Code, rr.Body.String())
			}
			results <- imageResult{out["file"], content, err}
		}(i)
	}
	wg.Wait()
	close(results)
	names := map[string]bool{}
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if names[result.name] {
			t.Fatal("duplicate image path")
		}
		names[result.name] = true
		b, err := os.ReadFile(filepath.Join(dir, result.name))
		if err != nil || string(b) != result.content {
			t.Fatal("concurrent image overwritten")
		}
	}
}
