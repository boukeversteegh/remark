package main

// Structured reading is a projection of readParse, the CLI's existing parser.
// It never starts the window, a monitor, or a file watcher.
import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type conversationDocument struct {
	Schema      string               `json:"schema"`
	Version     int                  `json:"version"`
	FileHash    string               `json:"file_hash"`
	ByteLength  int                  `json:"byte_length"`
	BOM         bool                 `json:"bom"`
	LineEndings string               `json:"line_endings"`
	Threads     []conversationThread `json:"threads"`
}
type conversationThread struct {
	Selector   string                `json:"selector"`
	Title      string                `json:"title"`
	Section    string                `json:"section"`
	Resolvable bool                  `json:"resolvable"`
	Resolved   bool                  `json:"resolved"`
	Flat       bool                  `json:"flat"`
	Messages   []conversationMessage `json:"messages"`
}
type conversationMessage struct {
	Kind           string              `json:"kind"`
	Tags           []string            `json:"tags"`
	Reactions      []string            `json:"reactions"`
	ImageRefs      []conversationImage `json:"image_refs"`
	Selector       string              `json:"selector"`
	LineSelector   string              `json:"line_selector"`
	Author         string              `json:"author"`
	Time           string              `json:"time"`
	Title          string              `json:"title"`
	BodyMD         string              `json:"body_md"`
	BodyMDFull     string              `json:"body_md_full"`
	ParentSelector string              `json:"parent_selector"`
	ThreadSelector string              `json:"thread_selector"`
	Depth          int                 `json:"depth"`
	Resolvable     bool                `json:"resolvable"`
	Resolved       bool                `json:"resolved"`
	SeenBy         []string            `json:"seen_by"`
	Anchor         conversationAnchor  `json:"anchor"`
	Source         conversationSource  `json:"source"`
	SourceMD       *string             `json:"source_md,omitempty"`
}
type conversationAnchor struct {
	Hash       string `json:"hash"`
	HashKind   string `json:"hash_kind"`
	Occurrence int    `json:"occurrence"`
}
type conversationImage struct {
	Destination string `json:"destination"`
	Alt         string `json:"alt"`
	Kind        string `json:"kind"`
}
type conversationSource struct {
	StartLine      int      `json:"start_line"`
	OwnEndLine     int      `json:"own_end_line"`
	SubtreeEndLine int      `json:"subtree_end_line"`
	TailSpans      [][2]int `json:"tail_spans"`
}

// A state marker's single separating space is syntax, not body content.
// Preserve any additional spaces (a Markdown hard break) and unknown markers.
func conversationWithoutMarker(s string, re *regexp.Regexp) string {
	spans := re.FindAllStringIndex(s, -1)
	for i := len(spans) - 1; i >= 0; i-- {
		start, end := spans[i][0], spans[i][1]
		if start > 0 && s[start-1] == ' ' {
			start--
		}
		s = s[:start] + s[end:]
	}
	return s
}

// Body indentation is Markdown, not whitespace to discard. Only remove the
// comment's structural indent; in particular keep code/list indents and the
// two trailing spaces that represent a Markdown line break.
func conversationBodyFull(lines []string, n *readNode) string {
	inline := n.text
	// readParse intentionally trims presentation text. Recover the same
	// parser's inline capture here so a hard Markdown break survives.
	raw := ""
	if m := monItemRe.FindStringSubmatch(lines[n.start]); m != nil {
		raw = m[3]
	} else if m := monPlainRe.FindStringSubmatch(lines[n.start]); m != nil {
		raw = m[2]
	}
	if raw != "" {
		raw = conversationWithoutMarker(conversationWithoutMarker(raw, monSeenRe), monMarkerRe)
		prefix := n.author + ":"
		if n.time != "" {
			prefix = n.author + " (" + n.time + "):"
		}
		if strings.HasPrefix(raw, prefix) {
			inline = strings.TrimPrefix(raw[len(prefix):], " ")
		} else if _, _, rest, ok := monParseAuthor(raw); ok {
			inline = rest
		}
	}
	out := []string{inline}
	appendSpan := func(start, end int) {
		for i := start; i < end && i < len(lines); i++ {
			l := lines[i]
			prefix := strings.Repeat(" ", n.indent+2)
			out = append(out, strings.TrimPrefix(l, prefix))
		}
	}
	appendSpan(n.start+1, n.ownEnd)
	for _, span := range n.tails {
		appendSpan(span[0], span[1])
	}
	for len(out) > 0 && strings.TrimSpace(out[0]) == "" {
		out = out[1:]
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

func conversationBody(lines []string, n *readNode) string {
	body := conversationBodyFull(lines, n)
	if n.title == "" {
		return body
	}
	parts := strings.Split(body, "\n")
	if len(parts) > 0 && strings.TrimSpace(parts[0]) == "**"+n.title+"**" {
		parts = parts[1:]
		for len(parts) > 0 && strings.TrimSpace(parts[0]) == "" {
			parts = parts[1:]
		}
	}
	return strings.Join(parts, "\n")
}

func conversationJSON(data []byte, includeSource bool) (conversationDocument, error) {
	doc := conversationDocument{Schema: "remark.conversations", Version: 1, FileHash: hashBytes(data), ByteLength: len(data), BOM: bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}), Threads: []conversationThread{}}
	if !utf8.Valid(data) {
		return doc, fmt.Errorf("structured reading requires UTF-8")
	}
	crlf := bytes.Count(data, []byte("\r\n"))
	lf := bytes.Count(data, []byte("\n"))
	switch {
	case crlf > 0 && crlf == lf:
		doc.LineEndings = "crlf"
	case crlf > 0:
		doc.LineEndings = "mixed"
	case lf > 0:
		doc.LineEndings = "lf"
	default:
		doc.LineEndings = "none"
	}
	lines, roots, all := readParse(string(data))
	counts := map[string]int{}
	for _, n := range all {
		if n.time != "" {
			counts[n.time]++
		}
	}
	ordinals := map[string]int{}
	selectors := map[*readNode]string{}
	for _, n := range all {
		s := n.time
		if s == "" {
			s = "@" + strconv.Itoa(n.start+1)
		} else {
			ordinals[s]++
			if counts[s] > 1 {
				s += "#" + strconv.Itoa(ordinals[n.time])
			}
		}
		selectors[n] = s
	}
	occurrences := map[string]int{}
	for _, root := range roots {
		thread := conversationThread{Selector: selectors[root], Title: root.title, Section: root.section, Resolvable: root.resolvable, Resolved: root.checked, Flat: true, Messages: []conversationMessage{}}
		var visit func(*readNode, int)
		visit = func(n *readNode, depth int) {
			body := conversationBody(lines, n)
			// This anchor deliberately has a named algorithm: it is not the
			// window's JavaScript hash, nor an authenticated identity.
			identity, _ := json.Marshal([]string{n.author, n.time, n.title, body})
			hash := hashBytes(identity)
			occ := occurrences[hash]
			occurrences[hash]++
			m := conversationMessage{Selector: selectors[n], LineSelector: "@" + strconv.Itoa(n.start+1), Author: n.author, Time: n.time, Title: n.title, BodyMD: body, ThreadSelector: selectors[root], Depth: depth, Resolvable: n.resolvable, Resolved: n.checked, SeenBy: []string{}, Anchor: conversationAnchor{hash, "sha256-own-content-v1", occ}, Source: conversationSource{n.start + 1, n.ownEnd + 1, readSubtreeEnd(n) + 1, [][2]int{}}}
			m.Kind = "message"
			m.BodyMDFull = conversationBodyFull(lines, n)
			m.ImageRefs = conversationImages(body)
			tags, bare := readNodeTags(lines, n)
			m.Tags = append([]string{}, tags...)
			m.Reactions = append([]string{}, readReactions(lines, n)...)
			if bare {
				m.Kind = "reader-metadata"
			}
			if n.parent != nil {
				m.ParentSelector = selectors[n.parent]
			}
			if depth > 1 {
				thread.Flat = false
			}
			for _, match := range writeSeenRe.FindAllStringSubmatch(lines[n.start], -1) {
				for _, name := range strings.Split(match[1], ",") {
					if name = strings.TrimSpace(name); name != "" {
						m.SeenBy = append(m.SeenBy, name)
					}
				}
			}
			for _, span := range n.tails {
				m.Source.TailSpans = append(m.Source.TailSpans, [2]int{span[0] + 1, span[1] + 1})
			}
			if includeSource {
				own := append([]string{}, lines[n.start:n.ownEnd]...)
				for _, span := range n.tails {
					own = append(own, lines[span[0]:span[1]]...)
				}
				s := strings.Join(own, "\n")
				m.SourceMD = &s
			}
			thread.Messages = append(thread.Messages, m)
			for _, child := range n.children {
				visit(child, depth+1)
			}
		}
		visit(root, 0)
		doc.Threads = append(doc.Threads, thread)
	}
	return doc, nil
}
