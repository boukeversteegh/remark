package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed ui
var uiFS embed.FS

// writeMu serializes our own writes per file path.
var writeMu sync.Map

func pathMutex(p string) *sync.Mutex {
	m, _ := writeMu.LoadOrStore(p, &sync.Mutex{})
	return m.(*sync.Mutex)
}

func hashBytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

type fileState struct {
	Content string `json:"content"`
	Hash    string `json:"hash"`
	Mtime   int64  `json:"mtime"`
}

func readState(path string) (*fileState, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	st, _ := os.Stat(path)
	var mt int64
	if st != nil {
		mt = st.ModTime().UnixMilli()
	}
	return &fileState{Content: string(b), Hash: hashBytes(b), Mtime: mt}, nil
}

func handleGetFile(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	st, err := readState(p)
	if err != nil {
		jsonOut(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, st)
}

type saveReq struct {
	Path     string `json:"path"`
	BaseHash string `json:"baseHash"`
	Content  string `json:"content"`
}

// handlePostFile is a compare-and-swap write: it only writes if the file on
// disk still matches baseHash; otherwise it returns 409 with the fresh
// content so the client can re-apply its pending operations and retry.
// handleVerbReply posts one reply: the path comes from the query, so the
// gateway's sharing check covers it like every other document request, and
// the body carries only the operation.
func handleVerbReply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sel       string `json:"sel"`
		As        string `json:"as"`
		Text      string `json:"text"`
		Subthread bool   `json:"subthread"`
		Again     bool   `json:"again"`
		Opener    bool   `json:"opener"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" || req.Sel == "" || req.As == "" {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path, sel and as are required"})
		return
	}
	mu := pathMutex(path)
	mu.Lock()
	defer mu.Unlock()
	out, err := writeReply(writeArgs{
		file: path, sel: req.Sel, as: req.As, text: req.Text,
		subthread: req.Subthread, again: req.Again, opener: req.Opener,
	})
	if err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, out)
}

// handleVerbSeen moves one read-marker. A read-marker used to cost a copy
// of the document; it costs its own size now.
func handleVerbSeen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sel string `json:"sel"`
		As  string `json:"as"`
		On  *bool  `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" || req.Sel == "" || req.As == "" {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path, sel and as are required"})
		return
	}
	on := req.On == nil || *req.On
	mu := pathMutex(path)
	mu.Lock()
	defer mu.Unlock()
	out, err := writeSeen(writeArgs{file: path, sel: req.Sel, as: req.As}, on)
	if err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, out)
}

// handleVerbEdit rewrites one comment's body, and handleVerbDelete removes
// a comment of your own with its subtree. Both name the document in the
// query, so the gateway's sharing check covers them.
func handleVerbEdit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sel    string `json:"sel"`
		As     string `json:"as"`
		Text   string `json:"text"`
		Opener *bool  `json:"opener"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" || req.Sel == "" {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path and sel are required"})
		return
	}
	mu := pathMutex(path)
	mu.Lock()
	defer mu.Unlock()
	out, err := writeEdit(writeArgs{file: path, sel: req.Sel, as: req.As, text: req.Text}, req.Opener)
	if err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, out)
}

func handleVerbDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sel string `json:"sel"`
		As  string `json:"as"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" || req.Sel == "" || req.As == "" {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path, sel and as are required"})
		return
	}
	mu := pathMutex(path)
	mu.Lock()
	defer mu.Unlock()
	out, err := writeDelete(writeArgs{file: path, sel: req.Sel, as: req.As})
	if err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, out)
}

// handleVerbThread opens a new thread. The anchor names where it goes:
// after a comment, at the end of a section, or at the end of the file.
func handleVerbThread(w http.ResponseWriter, r *http.Request) {
	var req struct {
		As      string `json:"as"`
		Text    string `json:"text"`
		Title   string `json:"title"`
		After   string `json:"after"`
		Section string `json:"section"`
		End     bool   `json:"end"`
		Plain   bool   `json:"plain"`
		Again   bool   `json:"again"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" || req.As == "" {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path and as are required"})
		return
	}
	if req.After == "" && req.Section == "" && !req.End {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "one of after, section or end is required"})
		return
	}
	mu := pathMutex(path)
	mu.Lock()
	defer mu.Unlock()
	out, err := writeThread(writeArgs{
		file: path, as: req.As, text: req.Text, title: req.Title,
		after: req.After, section: req.Section, end: req.End,
		plain: req.Plain, again: req.Again,
	})
	if err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, out)
}

func handlePostFile(w http.ResponseWriter, r *http.Request) {
	var req saveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	mu := pathMutex(req.Path)
	mu.Lock()
	defer mu.Unlock()
	lock, err := acquireDocumentLock(req.Path, 10*time.Second)
	if err != nil {
		jsonOut(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	defer lock.release()
	req.Path = lock.target

	cur, err := readState(req.Path)
	if err != nil {
		jsonOut(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if cur.Hash != req.BaseHash {
		jsonOut(w, http.StatusConflict, cur)
		return
	}

	if err := replaceDocument(req.Path, []byte(req.Content), req.BaseHash); err != nil {
		if err == errDocumentChanged {
			fresh, _ := readState(req.Path)
			jsonOut(w, http.StatusConflict, fresh)
			return
		}
		jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, map[string]string{"hash": hashBytes([]byte(req.Content))})
}

// handleEvents streams file changes over SSE. Each connection polls the
// file's mtime/size cheaply and pushes full content when the hash changes.
func handleEvents(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// an open watcher means a human is looking at this file — announce the
	// local profile for the presence panel while the stream lives
	var me string
	if prefsGetKey("me", &me) && me != "" {
		stop := make(chan struct{})
		defer close(stop)
		_ = presenceAnnounce(me, "human", nil, []string{p}, stop)
	}

	var lastHash string
	var lastMtime int64
	var lastSize int64
	if st, err := os.Stat(p); err == nil {
		lastMtime = st.ModTime().UnixMilli()
		lastSize = st.Size()
		if b, err := os.ReadFile(p); err == nil {
			lastHash = hashBytes(b)
		}
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case <-ticker.C:
			st, err := os.Stat(p)
			if err != nil {
				continue
			}
			mt, sz := st.ModTime().UnixMilli(), st.Size()
			if mt == lastMtime && sz == lastSize {
				continue
			}
			lastMtime, lastSize = mt, sz
			state, err := readState(p)
			if err != nil || state.Hash == lastHash {
				continue
			}
			lastHash = state.Hash
			b, _ := json.Marshal(state)
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		}
	}
}

var imageNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// handlePostImage stores pasted image bytes next to the document and returns
// the relative filename to embed. Query: path (the md file), name (optional
// clipboard filename), ext (fallback extension from the MIME type).
func handlePostImage(w http.ResponseWriter, r *http.Request) {
	docPath := r.URL.Query().Get("path")
	if docPath == "" {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path required"})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	if err != nil || len(data) == 0 {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "no image data"})
		return
	}
	ext := r.URL.Query().Get("ext")
	if ext == "" {
		ext = "png"
	}
	ext = imageNameRe.ReplaceAllString(ext, "-")
	name := imageNameRe.ReplaceAllString(r.URL.Query().Get("name"), "-")
	// generic clipboard names carry no information — synthesize from the doc
	if name == "" || name == "image.png" || name == "image" {
		stem := strings.TrimSuffix(filepath.Base(docPath), filepath.Ext(docPath))
		name = stem + "-" + time.Now().Format("20060102-150405") + "." + ext
	} else if filepath.Ext(name) == "" {
		name += "." + ext
	}
	dir := filepath.Dir(docPath)
	final := name
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	for i := 2; ; i++ {
		f, err := os.OpenFile(filepath.Join(dir, final), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err == nil {
			_, err = f.Write(data)
			if err == nil {
				err = f.Sync()
			}
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
			if err != nil {
				jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			break
		}
		if !os.IsExist(err) {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		final = fmt.Sprintf("%s-%d%s", stem, i, filepath.Ext(name))
	}
	jsonOut(w, http.StatusOK, map[string]string{"file": final})
}

// uiReady closes once the frontend reports its first paint — the window
// stays hidden behind the splash until then.
var uiReady = make(chan struct{})
var uiReadyOnce sync.Once

// prefs: a small JSON blob under the OS config dir, shared by all remark
// instances (one process per open file/window). POST merges top-level keys;
// a null value deletes a key.
var prefsMu sync.Mutex

// processStart is when this window came up: a restart-all asked for before
// that is not meant for it.
var processStart = time.Now()

// selfStamp is the size and mtime of this process's binary as it was at
// start; selfUpdated compares the file now at that path against it
var selfStamp = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	st, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d|%d", st.Size(), st.ModTime().UnixNano())
}()

// selfCurrentStamp is the size|mtime of whatever binary sits at this
// process's path right now ("" when unknown).
func selfCurrentStamp() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	st, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d|%d", st.Size(), st.ModTime().UnixNano())
}

func selfUpdated() bool {
	cur := selfCurrentStamp()
	return selfStamp != "" && cur != "" && cur != selfStamp
}

func prefsPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "remark", "prefs.json")
}

// prefsGetKey / prefsSetKey give in-process code (e.g. window-bounds
// tracking) access to the same merged prefs store the client uses.
func prefsGetKey(key string, out any) bool {
	prefsMu.Lock()
	defer prefsMu.Unlock()
	b, err := os.ReadFile(prefsPath())
	if err != nil {
		return false
	}
	cur := map[string]json.RawMessage{}
	if json.Unmarshal(b, &cur) != nil {
		return false
	}
	raw, ok := cur[key]
	return ok && json.Unmarshal(raw, out) == nil
}

func prefsSetKey(key string, v any) {
	prefsMu.Lock()
	defer prefsMu.Unlock()
	cur := map[string]json.RawMessage{}
	if b, err := os.ReadFile(prefsPath()); err == nil {
		json.Unmarshal(b, &cur)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	cur[key] = raw
	os.MkdirAll(filepath.Dir(prefsPath()), 0o755)
	b, _ := json.Marshal(cur)
	os.WriteFile(prefsPath(), b, 0o644)
}

func handleGetPrefs(w http.ResponseWriter, r *http.Request) {
	// a group member gets a synthetic prefs blob: the group, its documents
	// as the landing list, and NOTHING of the owner's profile — members
	// name themselves on their own device
	if gid := r.Header.Get("X-Remark-Group"); gid != "" {
		g, ok := groupByID(gid)
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var owner string
		prefsGetKey("me", &owner)
		docs := g.Docs
		if docs == nil {
			docs = []string{}
		}
		// the owner's link patterns render on members' screens too: they
		// shape how the shared text reads, not who anyone is
		var links json.RawMessage
		if !prefsGetKey("linkRules", &links) {
			links = json.RawMessage("[]")
		}
		jsonOut(w, http.StatusOK, map[string]any{
			"gateway":   true,
			"linkRules": links,
			"recents":   docs,
			"group": map[string]any{
				"id": g.ID, "name": g.Name, "owner": owner,
				"members": groupMemberNames(g),
			},
		})
		return
	}
	prefsMu.Lock()
	defer prefsMu.Unlock()
	b, err := os.ReadFile(prefsPath())
	if err != nil {
		b = []byte("{}")
	}
	if gatewayMode {
		// the phone's landing page lists the shared documents, not the PC's
		// recents; the profile (name, aliases) is inherited as is
		cur := map[string]json.RawMessage{}
		json.Unmarshal(b, &cur)
		docs := gatewayDocs()
		if docs == nil {
			docs = []string{}
		}
		raw, _ := json.Marshal(docs)
		cur["recents"] = raw
		cur["gateway"] = json.RawMessage("true")
		b, _ = json.Marshal(cur)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func handlePostPrefs(w http.ResponseWriter, r *http.Request) {
	var patch map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	prefsMu.Lock()
	defer prefsMu.Unlock()
	cur := map[string]json.RawMessage{}
	if b, err := os.ReadFile(prefsPath()); err == nil {
		json.Unmarshal(b, &cur)
	}
	for k, v := range patch {
		if string(v) == "null" {
			delete(cur, k)
		} else {
			cur[k] = v
		}
	}
	os.MkdirAll(filepath.Dir(prefsPath()), 0o755)
	b, _ := json.Marshal(cur)
	if err := os.WriteFile(prefsPath(), b, 0o644); err != nil {
		jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(uiFS, "ui")
	fileServer := http.FileServer(http.FS(sub))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			if r.URL.Query().Get("t") != token {
				// a page load with a missing or stale code: the pairing page,
				// styled like the app, with a field for the code
				b, _ := fs.ReadFile(sub, "pair.html")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusForbidden)
				w.Write(b)
				return
			}
			b, _ := fs.ReadFile(sub, "index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(b)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /api/file", authed(handleGetFile))
	mux.HandleFunc("POST /api/file", authed(handlePostFile))
	// the write verbs, as the CLI has them: a client says what to write,
	// not what the whole file should now say. A comment costs its own size
	// instead of a copy of the document, which is what a link away from the
	// machine can actually carry.
	mux.HandleFunc("POST /api/reply", authed(handleVerbReply))
	mux.HandleFunc("POST /api/seen", authed(handleVerbSeen))
	mux.HandleFunc("POST /api/edit", authed(handleVerbEdit))
	mux.HandleFunc("POST /api/delete", authed(handleVerbDelete))
	mux.HandleFunc("POST /api/check", authed(handleVerbCheck))
	mux.HandleFunc("POST /api/thread", authed(handleVerbThread))
	mux.HandleFunc("GET /api/events", authed(handleEvents))
	mux.HandleFunc("GET /api/pickfile", authed(func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, http.StatusOK, map[string]string{"path": pickFile(r.URL.Query().Get("dir"))})
	}))
	mux.HandleFunc("GET /api/prefs", authed(handleGetPrefs))
	mux.HandleFunc("POST /api/prefs", authed(handlePostPrefs))
	mux.HandleFunc("GET /api/uiready", authed(func(w http.ResponseWriter, r *http.Request) {
		uiReadyOnce.Do(func() { close(uiReady) })
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/presence", authed(func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, http.StatusOK, presenceList(r.URL.Query().Get("path")))
	}))
	// the gateway (the phone's way in) is a separate process; any window
	// controls it from here: status, start, stop, share this document,
	// rotate the pairing code, and the QR the phone scans
	mux.HandleFunc("GET /api/gateway", authed(func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, http.StatusOK, gatewayStatusJSON(r.URL.Query().Get("path")))
	}))
	mux.HandleFunc("POST /api/gateway/start", authed(func(w http.ResponseWriter, r *http.Request) {
		if _, alive := gatewayReadRecord(); !alive {
			if err := gatewayStartDetached(); err != nil {
				jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			for i := 0; i < 30; i++ { // give it a moment to write its record
				time.Sleep(100 * time.Millisecond)
				if _, alive := gatewayReadRecord(); alive {
					break
				}
			}
		}
		jsonOut(w, http.StatusOK, gatewayStatusJSON(r.URL.Query().Get("path")))
	}))
	mux.HandleFunc("POST /api/gateway/stop", authed(func(w http.ResponseWriter, r *http.Request) {
		if rec, alive := gatewayReadRecord(); alive {
			if p, err := os.FindProcess(rec.PID); err == nil {
				p.Kill()
			}
			gatewayClearPID(rec)
		}
		jsonOut(w, http.StatusOK, gatewayStatusJSON(r.URL.Query().Get("path")))
	}))
	mux.HandleFunc("POST /api/gateway/share", authed(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if p == "" {
			jsonOut(w, http.StatusBadRequest, map[string]string{"error": "missing path"})
			return
		}
		gatewayToggle(p, r.URL.Query().Get("on") != "0")
		jsonOut(w, http.StatusOK, gatewayStatusJSON(p))
	}))
	mux.HandleFunc("POST /api/gateway/rotate", authed(func(w http.ResponseWriter, r *http.Request) {
		if _, err := gatewayRotate(); err != nil {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, http.StatusOK, gatewayStatusJSON(r.URL.Query().Get("path")))
	}))
	mux.HandleFunc("GET /api/gateway/qr.png", authed(func(w http.ResponseWriter, r *http.Request) {
		rec, alive := gatewayReadRecord()
		if !alive {
			http.Error(w, "gateway not running", http.StatusNotFound)
			return
		}
		png, err := gatewayQRPNG(rec)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(png)
	}))
	// group sharing management (a window's Phone panel): the registry is a
	// shared file the gateway re-reads per request, so every change below
	// reaches a running gateway at once, no restart
	mux.HandleFunc("GET /api/groups", authed(func(w http.ResponseWriter, r *http.Request) {
		rec, alive := gatewayReadRecord()
		out := []map[string]any{}
		for _, g := range gatewayGroups() {
			out = append(out, groupJSON(rec, alive, g))
		}
		jsonOut(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /api/groups/new", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if strings.TrimSpace(body.Name) == "" {
			jsonOut(w, http.StatusBadRequest, map[string]string{"error": "missing name"})
			return
		}
		rec, alive := gatewayReadRecord()
		jsonOut(w, http.StatusOK, groupJSON(rec, alive, groupNew(strings.TrimSpace(body.Name))))
	}))
	mux.HandleFunc("POST /api/groups/delete", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		jsonOut(w, http.StatusOK, map[string]bool{"ok": groupDelete(body.ID)})
	}))
	mux.HandleFunc("POST /api/groups/doc", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID   string `json:"id"`
			Path string `json:"path"`
			On   bool   `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		g, ok := groupToggleDoc(body.ID, body.Path, body.On)
		if !ok {
			jsonOut(w, http.StatusNotFound, map[string]string{"error": "no such group"})
			return
		}
		rec, alive := gatewayReadRecord()
		jsonOut(w, http.StatusOK, groupJSON(rec, alive, g))
	}))
	mux.HandleFunc("POST /api/groups/member/remove", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		g, ok := groupRemoveMember(body.ID, body.Name)
		if !ok {
			jsonOut(w, http.StatusNotFound, map[string]string{"error": "no such group"})
			return
		}
		rec, alive := gatewayReadRecord()
		jsonOut(w, http.StatusOK, groupJSON(rec, alive, g))
	}))
	mux.HandleFunc("POST /api/groups/rotate", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		g, ok := groupRotate(body.ID)
		if !ok {
			jsonOut(w, http.StatusNotFound, map[string]string{"error": "no such group"})
			return
		}
		rec, alive := gatewayReadRecord()
		jsonOut(w, http.StatusOK, groupJSON(rec, alive, g))
	}))
	mux.HandleFunc("GET /api/groups/qr.png", authed(func(w http.ResponseWriter, r *http.Request) {
		g, ok := groupByID(r.URL.Query().Get("id"))
		if !ok {
			http.Error(w, "no such group", http.StatusNotFound)
			return
		}
		// a stopped gateway has no live port: the code would encode a URL
		// nobody can open
		rec, alive := gatewayReadRecord()
		if !alive {
			http.Error(w, "gateway not running", http.StatusNotFound)
			return
		}
		png, err := qrcode.Encode(groupURL(rec, g), qrcode.Medium, 320)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(png)
	}))
	// a group member's own view of the group, and joining it by name; both
	// only reachable with a group token (the gateway wrapper sets the header)
	mux.HandleFunc("GET /api/group", authed(func(w http.ResponseWriter, r *http.Request) {
		g, ok := groupByID(r.Header.Get("X-Remark-Group"))
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var owner string
		prefsGetKey("me", &owner)
		docs := g.Docs
		if docs == nil {
			docs = []string{}
		}
		jsonOut(w, http.StatusOK, map[string]any{
			"id": g.ID, "name": g.Name, "owner": owner,
			"members": groupMemberNames(g), "docs": docs,
		})
	}))
	mux.HandleFunc("POST /api/group/join", authed(func(w http.ResponseWriter, r *http.Request) {
		gid := r.Header.Get("X-Remark-Group")
		var body struct {
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		g, ok := groupJoin(gid, body.Name)
		if !ok {
			jsonOut(w, http.StatusBadRequest, map[string]string{"error": "missing group or name"})
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"ok": true, "members": groupMemberNames(g)})
	}))
	// the native Open-with dialog for the current document: the system's
	// own configured-apps list, nothing to scrape or cache
	mux.HandleFunc("POST /api/openwith", authed(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		abs, err := filepath.Abs(p)
		if p == "" || err != nil {
			jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path required"})
			return
		}
		// owned by the window when there is one, so the dialog lands on the
		// window's monitor; a bare -serve process falls back to the shell
		if !openWithDialog(abs) {
			if err := exec.Command("rundll32.exe", "shell32.dll,OpenAs_RunDLL", abs).Start(); err != nil {
				jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	// the firewall stands between a listening gateway and the phone; Windows
	// will not re-raise its own "allow access" alert once any rule exists, so
	// remark asks for consent once (UAC) and writes the rule itself
	// Settings is a window of its own: raised when it is already open,
	// started otherwise
	mux.HandleFunc("POST /api/settings/open", authed(func(w http.ResponseWriter, r *http.Request) {
		if !raiseWindowTitled(settingsTitle) {
			exe, err := os.Executable()
			if err == nil {
				err = exec.Command(exe, "-settings").Start()
			}
			if err != nil {
				jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/firewall/allow", authed(func(w http.ResponseWriter, r *http.Request) {
		// the rule is scoped to the binary, not to a port: the gateway picks a
		// new port freely and the permission still holds
		if err := firewallRequestAllow(); err != nil {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	// direct messages: open <name>'s channel in its own window, addressed to
	// one running instance (sid) — that window stamps what it sends with
	// <!--to:sid--> so only that monitor's feed gets it
	mux.HandleFunc("POST /api/dm", authed(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name == "" {
			jsonOut(w, http.StatusBadRequest, map[string]string{"error": "missing name"})
			return
		}
		channel := dmEnsure(name)
		exe, err := os.Executable()
		if err != nil {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		args := []string{}
		if to := strings.TrimSpace(r.URL.Query().Get("to")); to != "" {
			args = append(args, "-to", to)
		}
		args = append(args, channel)
		if err := exec.Command(exe, args...).Start(); err != nil {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"ok": true, "path": channel})
	}))
	// self-update awareness: `remark install` moves the running binary aside
	// and puts the new one at the same path, so a running instance can tell
	// a newer build arrived by watching its own path; the UI offers a restart
	mux.HandleFunc("GET /api/update", authed(func(w http.ResponseWriter, r *http.Request) {
		// "stamp" identifies the build now at the path, so the UI can notify
		// once per distinct update — a dismissal covers that build only
		jsonOut(w, http.StatusOK, map[string]any{"updated": selfUpdated(), "stamp": selfCurrentStamp(),
			"gateway": gatewayMode, "restartAll": restartAllPending(processStart)})
	}))
	// what the newer binary at this path knows that this process does not
	// (entries keyed on title); ok=false means it could not be asked and the
	// list is this build's whole changelog instead
	mux.HandleFunc("GET /api/whatsnew", authed(func(w http.ResponseWriter, r *http.Request) {
		// ?since=seen: this build's entries this MACHINE has not shown yet
		// (the "updated elsewhere" case), instead of the newer-binary diff
		if r.URL.Query().Get("since") == "seen" {
			// &ack=1 records them as shown IN THE SAME CALL. Acking separately
			// raced the read: whichever landed first decided, and when the ack
			// won the panel opened empty, which is how entries went missing.
			entries := changelogUnseen()
			if r.URL.Query().Get("ack") == "1" {
				changelogAck()
			}
			jsonOut(w, http.StatusOK, map[string]any{"ok": true, "entries": entries})
			return
		}
		entries, ok := whatsNew()
		if !ok {
			entries = changelogEntries(changelogText)
		}
		jsonOut(w, http.StatusOK, map[string]any{"ok": ok, "entries": entries})
	}))
	mux.HandleFunc("POST /api/whatsnew/ack", authed(func(w http.ResponseWriter, r *http.Request) {
		changelogAck()
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	// "restart all": leave a mark every window sees on its next poll, so each
	// restarts itself. No window needs another's port or token for that.
	mux.HandleFunc("POST /api/restartall", authed(func(w http.ResponseWriter, r *http.Request) {
		if err := restartAllRequest(); err != nil {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/restart", authed(func(w http.ResponseWriter, r *http.Request) {
		exe, err := os.Executable()
		if err != nil {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		args := []string{}
		if p := r.URL.Query().Get("path"); p != "" {
			args = append(args, p)
		}
		// Stand down only once the replacement says it is serving. A window
		// that closes and never comes back is the worst outcome here — worse
		// than not restarting at all, because it takes away the way anything
		// else gets tested.
		if err := spawnReplacement(exec.Command(exe, args...), 10*time.Second); err != nil {
			jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
		go func() { time.Sleep(400 * time.Millisecond); os.Exit(0) }()
	}))
	// pasted images: bytes in, a filename next to the document out. The name
	// comes from the clipboard when it has a real one, else <mdname>-<stamp>;
	// collisions get -2, -3, …
	mux.HandleFunc("POST /api/image", authed(handlePostImage))
	// serve files relative to a document's folder (images referenced by the
	// markdown). Parent paths ("../shared/x.png") resolve the way markdown
	// means them; absolute paths, UNC paths and anything but a regular file
	// are refused, and the token keeps this private to the local window
	mux.HandleFunc("GET /api/asset", authed(func(w http.ResponseWriter, r *http.Request) {
		docDir := filepath.Dir(r.URL.Query().Get("path"))
		rel := filepath.FromSlash(r.URL.Query().Get("f"))
		if rel == "" || filepath.IsAbs(rel) || strings.HasPrefix(rel, `\\`) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		target := filepath.Join(docDir, rel)
		if st, err := os.Stat(target); err != nil || !st.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, target)
	}))
	// links in the rendered document open in the system browser, not the
	// app window; schemes are whitelisted so this can't be used to run things
	mux.HandleFunc("GET /api/openurl", authed(func(w http.ResponseWriter, r *http.Request) {
		u := r.URL.Query().Get("u")
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "mailto:") {
			openBrowser(u)
			jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "unsupported scheme"})
	}))
	// a relative link in the document, resolved against the document's
	// folder: markdown opens in a second remark window (exactly what
	// `remark other.md` does), any other existing file in its default app.
	// Only existing regular files qualify, so this cannot run anything.
	mux.HandleFunc("GET /api/openfile", authed(func(w http.ResponseWriter, r *http.Request) {
		doc := r.URL.Query().Get("path")
		href := r.URL.Query().Get("href")
		if i := strings.IndexAny(href, "#?"); i >= 0 {
			href = href[:i]
		}
		if u, err := url.PathUnescape(href); err == nil {
			href = u
		}
		if doc == "" || href == "" {
			jsonOut(w, http.StatusBadRequest, map[string]string{"error": "missing path or href"})
			return
		}
		target := filepath.FromSlash(href)
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(doc), target)
		}
		if st, err := os.Stat(target); err != nil || !st.Mode().IsRegular() {
			jsonOut(w, http.StatusNotFound, map[string]string{"error": "no such file: " + target})
			return
		}
		switch strings.ToLower(filepath.Ext(target)) {
		case ".md", ".markdown", ".mdown", ".mkd", ".txt":
			exe, err := os.Executable()
			if err == nil {
				err = exec.Command(exe, target).Start()
			}
			if err != nil {
				jsonOut(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			jsonOut(w, http.StatusOK, map[string]any{"ok": true, "remark": true, "path": target})
		default:
			openBrowser(target)
			jsonOut(w, http.StatusOK, map[string]any{"ok": true, "remark": false, "path": target})
		}
	}))
	return mux
}
