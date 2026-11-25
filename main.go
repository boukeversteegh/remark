package main

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var token string

// winKey is the prefs key this window's placement lives under: per document
// once one is open, the shared legacy "win" otherwise (and as fallback).
var winKey = "win"

// settingsTitle names the settings window; the page keeps it, and an open
// one is found by it
const settingsTitle = "Settings — remark"

func main() {
	attachConsole()
	go sweepOldBinaries()
	if len(os.Args) > 1 && os.Args[1] == "help" {
		runHelp(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "monitor" {
		runMonitor(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "install" {
		runInstall()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "hook" {
		runHook(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "read" {
		runRead(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "stamp" {
		runStamp(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "seen" {
		runSeen(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "resolve" {
		runResolve(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "delete" {
		runDelete(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "edit" {
		runEdit(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "reply" {
		runReply(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "thread" {
		runThread(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "unseen" {
		runUnseen(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "query" {
		runQuery(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "tag" {
		runTag(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "tags" {
		runTags(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "dm" {
		runDm(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "changelog" {
		runChangelog()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "gateway" {
		runGateway(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "recent" {
		// one path per line, so an agent can do:
		//   remark monitor $(remark recent) -as <name>
		// "remark recent open" opens a window per recent file instead.
		var rec []string
		prefsGetKey("recents", &rec)
		if len(os.Args) > 2 && os.Args[2] == "open" {
			exe, err := os.Executable()
			if err != nil {
				fmt.Fprintln(os.Stderr, "remark recent open:", err)
				os.Exit(1)
			}
			n := 0
			for _, p := range rec {
				if _, err := os.Stat(p); err == nil {
					if exec.Command(exe, p).Start() == nil {
						n++
					}
				}
			}
			fmt.Printf("remark: opening %d recent file(s)\n", n)
			return
		}
		for _, p := range rec {
			if _, err := os.Stat(p); err == nil {
				fmt.Println(p)
			}
		}
		return
	}
	port := flag.Int("port", 7333, "preferred port (falls back to next free)")
	browser := flag.Bool("browser", false, "open in the default browser instead of an app window")
	noOpen := flag.Bool("serve", false, "only run the server, do not open anything")
	fixedToken := flag.String("token", "", "use a fixed auth token instead of a random one (testing)")
	dmTo := flag.String("to", "", "DM channels: address messages written in this window to one running instance (its session id)")
	settings := flag.Bool("settings", false, "open the settings window instead of a document")
	flag.Usage = func() { fmt.Fprint(os.Stderr, agentHelp) }
	flag.Parse()

	// a parent waiting on this window (Restart) reads its address here. Taken
	// and cleared before any further window is spawned, so the answer comes
	// from the process that was asked.
	readyPath := os.Getenv(readyEnv)
	os.Unsetenv(readyEnv)

	// a positional that is not a .md file is almost always a mistyped
	// subcommand — fail instead of opening a window on a nonexistent file
	for _, a := range flag.Args() {
		if !strings.HasSuffix(strings.ToLower(a), ".md") {
			fmt.Fprintf(os.Stderr, "remark: %q is not a command or a .md file — see remark help\n", a)
			os.Exit(1)
		}
	}

	if *fixedToken != "" {
		token = *fixedToken
	} else {
		b := make([]byte, 16)
		rand.Read(b)
		token = hex.EncodeToString(b)
	}

	ln, p, err := listenLocal("127.0.0.1", *port, 20)
	if ln == nil {
		fmt.Fprintln(os.Stderr, "remark: could not bind a port:", err)
		os.Exit(1)
	}
	if p >= *port+20 || p < *port {
		fmt.Fprintln(os.Stderr, "remark:", excludedRangeNote(*port, 20, p))
	}

	// multiple documents (or globs), like monitor takes them: this process
	// keeps the first, every further document gets its own spawned window
	var docs []string
	for _, a := range flag.Args() {
		if m, _ := filepath.Glob(a); m != nil {
			docs = append(docs, m...)
		} else {
			docs = append(docs, a)
		}
	}
	if len(docs) > 1 {
		if exe, err := os.Executable(); err == nil {
			for _, f := range docs[1:] {
				exec.Command(exe, f).Start()
			}
		}
	}

	u := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", p, token)
	if *dmTo != "" {
		u += "&to=" + *dmTo // the page stamps its messages with <!--to:sid-->
	}
	title := "remark"
	first := ""
	if len(docs) > 0 {
		first = docs[0]
	}
	if *settings {
		// the same page in settings mode: its own window, with its own
		// remembered placement, and no document
		u += "&settings=1"
		title = settingsTitle
		winKey = "win:settings"
		first = ""
	}
	if f := first; f != "" {
		abs, err := filepath.Abs(f)
		if err == nil {
			// each document remembers its own window bounds — two documents
			// on two monitors must not fight over one placement
			winKey = "win:" + presenceNormPath(abs)
			u += "&f=" + url.QueryEscape(abs)
			title = filepath.Base(abs) + " — remark"
			// the document's own title beats its filename
			if b, err := os.ReadFile(abs); err == nil {
				for _, ln := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
					if strings.HasPrefix(ln, "# ") {
						if h := strings.TrimSpace(ln[2:]); h != "" {
							title = h + " — remark"
						}
						break
					}
				}
			}
		}
	}

	go func() {
		if err := http.Serve(ln, newMux()); err != nil {
			fmt.Fprintln(os.Stderr, "remark: server stopped:", err)
			os.Exit(1)
		}
	}()

	fmt.Println("remark listening on", u)

	// the handshake, written once the listener is bound and the mux is
	// serving — and deliberately BEFORE the window, because WebView2's
	// startup is the slow part and readiness here means "this process is
	// answering", which is the claim the old window needs before it goes
	if readyPath != "" {
		os.WriteFile(readyPath, []byte(ln.Addr().String()), 0o600)
	}

	switch {
	case *noOpen:
		select {}
	case *browser:
		openBrowser(u)
		select {}
	default:
		if !runWindow(u, title) {
			openBrowser(u)
			select {}
		}
	}
}
