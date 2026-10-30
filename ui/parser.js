// remark parser: parses a markdown document into blocks, recognising inline
// comment threads written as list items — either checkbox ("resolvable")
// items or plain-dash items:
//
//   - [ ] Author: comment text <!--rv-->
//
//     - Other: a nested reply (plain item, not resolvable)
//
// A nested item of EITHER form is a comment only when its text carries an
// authored timestamp (or "(now)") or a <!--thread-->/<!--rv--> marker —
// otherwise it is ordinary body list content of the enclosing comment
// (bare "- [ ]" task boxes included). A top-level item (either form) is a
// thread root when it carries the marker, or (for files written by hand)
// when it starts with a short "Author:" prefix. Ordinary task lists (e.g.
// an agent's task log) are left alone and rendered as plain markdown.
//
// Per-item state:
//   - resolvable: the item was written with a checkbox
//   - checked:    for resolvable items this means "resolved"
//   - seenBy:     readers listed in an optional <!--seen:A,B--> marker on
//                 the item's first line (stripped from display and hashes)
//
// It also applies operations (add thread / reply / resolve / seen / stamp)
// to a fresh copy of the document, anchoring by content hashes rather than
// line numbers so ops survive concurrent edits by other writers.

(function (root, factory) {
  if (typeof module !== 'undefined' && module.exports) module.exports = factory();
  else root.RvParser = factory();
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  var MARKER = '<!--thread-->';
  var MARKER_RE = /<!--\s*(?:rv|thread)\s*-->/;
  var MARKER_RE_G = /<!--\s*(?:rv|thread)\s*-->/g;
  var ITEM_RE = /^(\s*)- \[([ xX])\] (.*)$/;
  var PLAIN_ITEM_RE = /^(\s*)- (?!\[[ xX]\] )(\S.*)$/;
  var SEEN_RE = /<!--\s*seen:\s*([^>]*?)\s*-->/;
  var SEEN_RE_G = /<!--\s*seen:[^>]*-->/g;
  var SEEN_STRIP_RE = /[ \t]*<!--\s*seen:[^>]*-->/;
  var LIST_RE = /^(\s*)(?:[-*+]|\d+[.)])\s+/;
  var HEADING_RE = /^(#{1,6})\s+(.*)$/;
  var FENCE_RE = /^\s*(```|~~~)/;

  // ---- tags -------------------------------------------------------------
  // A tag is "#word" anywhere in a comment's text: a letter first, then
  // letters, digits, "-" or "_". Not inside code spans, fenced code or URLs;
  // "#123" is not a tag and neither is a "#r<digits>" comment reference.
  // Tags are case-insensitive and canonicalised to lower case. The Go side
  // (tags.go) carries the same regex — keep the two in step.
  // a tag starts the text or follows whitespace — "#x" glued to anything
  // (word chars, "(", link targets, url anchors) is not a tag
  var TAG_RE = /(^|\s)#([A-Za-z][\w-]*)/g;
  // "-#tag" in a bare-tag reply is a NEGATION: it removes the tag from the
  // parent's effective set (the author's text is never edited). The "-"
  // also keeps TAG_RE from reading the token as a positive tag.
  var TAG_NEG_RE = /(^|\s)-#([A-Za-z][\w-]*)/g;
  var TAG_REF_RE = /^r\d*$/; // "#r…" comment references, and a bare "#r"
  // hex colors ("#eaf3ff") are not tags: 3-8 hex chars with a digit in them
  var TAG_HEX_RE = /^(?=[a-f0-9]*\d)[a-f0-9]{3,8}$/;
  var TAG_CODE_RE = /`[^`\n]*`/g;
  var TAG_URL_RE = /https?:\/\/\S+/g;

  // strips fenced blocks, code spans and URLs so the tag scan cannot fire
  // inside them
  function tagScannable(text) {
    var out = [];
    var inFence = false;
    text.split('\n').forEach(function (l) {
      if (FENCE_RE.test(l)) { inFence = !inFence; return; }
      if (!inFence) out.push(l);
    });
    return out.join('\n').replace(TAG_CODE_RE, ' ').replace(TAG_URL_RE, ' ');
  }

  function extractTags(text) {
    var seen = {};
    var out = [];
    var s = tagScannable(text || '');
    var m;
    TAG_RE.lastIndex = 0;
    while ((m = TAG_RE.exec(s))) {
      var t = m[2].replace(/-+$/, '').toLowerCase();
      if (!t || TAG_REF_RE.test(t) || TAG_HEX_RE.test(t) || seen[t]) continue;
      seen[t] = true;
      out.push(t);
    }
    return out;
  }

  // negations: the "-#tag" tokens of a text, canonicalised like tags
  function extractNegTags(text) {
    var seen = {};
    var out = [];
    var s = tagScannable(text || '');
    var m;
    TAG_NEG_RE.lastIndex = 0;
    while ((m = TAG_NEG_RE.exec(s))) {
      var t = m[2].replace(/-+$/, '').toLowerCase();
      if (!t || TAG_REF_RE.test(t) || TAG_HEX_RE.test(t) || seen[t]) continue;
      seen[t] = true;
      out.push(t);
    }
    return out;
  }

  // ---- reactions ---------------------------------------------------------
  // An emoji in a reply that holds nothing else is a REACTION on the parent,
  // the same shape the reader tags use. Emoji inside ordinary prose stay
  // prose, exactly as "#tag" in a sentence stays a word.
  // A grapheme is: a pictographic character, plus any variation selector,
  // skin tone or ZWJ-joined continuation; or a keycap like 1️⃣; or a flag.
  var EMOJI_RE = new RegExp(
    '(?:\\p{RI}\\p{RI}' +                                  // flags
    '|[0-9#*]\\uFE0F?\\u20E3' +                            // keycaps
    '|\\p{Extended_Pictographic}(?:\\uFE0F|\\uFE0E)?' +
    '(?:[\\u{1F3FB}-\\u{1F3FF}])?' +
    '(?:\\u200D\\p{Extended_Pictographic}(?:\\uFE0F)?(?:[\\u{1F3FB}-\\u{1F3FF}])?)*' +
    ')', 'gu');

  function extractEmoji(text) {
    var seen = {};
    var out = [];
    var m;
    EMOJI_RE.lastIndex = 0;
    while ((m = EMOJI_RE.exec(text || ''))) {
      var e = m[0];
      // a lone digit or "#" is only a keycap WITH the enclosing mark
      if (/^[0-9#*]$/.test(e)) continue;
      if (seen[e]) continue;
      seen[e] = true;
      out.push(e);
    }
    return out;
  }

  // a body that is nothing but tags and/or emoji: a reader tag, a reaction,
  // or both at once — it belongs to its parent rather than being a comment.
  // "-#tag" tokens count too: a reply may mix additions and removals.
  function isBareTags(text) {
    var s = (text || '').trim();
    if (!s) return false;
    var words = s.replace(EMOJI_RE, ' ').trim();
    if (words === '') return true; // emoji only
    var parts = words.split(/\s+/);
    for (var i = 0; i < parts.length; i++) {
      var w = parts[i];
      if (w.charAt(0) === '-') w = w.slice(1);
      if (!/^#[A-Za-z][\w-]*$/.test(w) || TAG_REF_RE.test(w.slice(1))) return false;
    }
    return true;
  }

  function hashText(s) {
    var h = 5381;
    for (var i = 0; i < s.length; i++) h = ((h * 33) ^ s.charCodeAt(i)) >>> 0;
    return h.toString(36);
  }

  function normalize(s) {
    return s.replace(MARKER_RE_G, '').replace(SEEN_RE_G, '')
      .replace(/\s+/g, ' ').trim().slice(0, 400);
  }

  // Matches EITHER item form and normalizes it into one shape, or null.
  // No comment-gating here — callers decide (checkbox items are always
  // comments when nested; plain items must pass isCommentText / the root
  // heuristic).
  function matchItemForm(line) {
    var m = line.match(ITEM_RE);
    if (m) return { indent: m[1].length, checked: m[2] !== ' ', resolvable: true, text: m[3] };
    m = line.match(PLAIN_ITEM_RE);
    if (m) return { indent: m[1].length, checked: false, resolvable: false, text: m[2] };
    return null;
  }

  // Gate for PLAIN "- " items only: they count as comments when explicitly
  // marked or when their text carries a TIMESTAMPED author prefix. The
  // timestamp is required because ordinary body bullets like "- Homepage:
  // the intro page" would otherwise read as comments by author "Homepage"
  // (and the auto-stamper would then write timestamps into them).
  function isCommentText(text) {
    if (MARKER_RE.test(text)) return true;
    var a = parseAuthor(text.replace(MARKER_RE_G, '').replace(SEEN_RE_G, '').trim());
    return !!a && TIME_RE.test(a.author);
  }

  function indentOf(line) {
    var m = line.match(/^ */);
    return m[0].length;
  }

  function isBlank(line) {
    return /^\s*$/.test(line);
  }

  // Optional timestamp suffix in the author prefix, embedded as plain text:
  // "Alice (2026-09-02 14:32): ...". "(now)" is the placeholder a writer
  // leaves when it does not want to invent a stamp: it makes the line a
  // comment right away, and the auto-stamper replaces it with the real time
  var TIME_RE = /\s*\((\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}(?::\d{2})?)?|now)\)$/;

  // "Author: rest" on the first line of an item body. Lenient — used for
  // display on items already inside a thread.
  function parseAuthor(firstLine) {
    var m = firstLine.match(/^(.{1,48}?):\s+(.*)$/);
    if (!m) {
      // "Author (ts):" with nothing after the colon — the writer uses this
      // for bodies that cannot sit inline (fences, lists, blank first line);
      // only the unambiguous timestamped prefix qualifies as empty-bodied.
      m = firstLine.match(/^(.{1,48}?):\s*$/);
      if (!m || !TIME_RE.test(m[1])) return null;
      m = [m[0], m[1], ''];
    }
    var name = m[1];
    if (/https?$/i.test(name) || name.indexOf('](') !== -1 || name.indexOf('`') !== -1 ||
        name.indexOf('[') !== -1 || name.indexOf('*') !== -1) return null;
    return { author: name.trim(), rest: m[2] };
  }

  // Strict heuristic for deciding a top-level checkbox item is a thread root
  // (only used when the <!--rv--> marker is absent): author must be a single
  // word, or an emoji/symbol-prefixed short name like "🤖 Agent".
  function isThreadRootText(text) {
    if (MARKER_RE.test(text)) return true;
    var a = parseAuthor(text);
    if (!a) return false;
    var name = a.author.replace(TIME_RE, '').trim();
    if (name.length > 24) return false;
    var words = name.split(/\s+/);
    if (words.length === 1) return true;
    var startsSymbol = /^[^A-Za-z0-9À-ɏ]/.test(name);
    return startsSymbol && words.length <= 3;
  }

  // Parses the comment-item tree starting at lines[start] (a thread root,
  // checkbox or plain form). Returns {item, end} where end is the last line
  // index belonging to the thread (trailing blank lines excluded).
  function parseItemTree(lines, start) {
    var m = matchItemForm(lines[start]);
    var rootIndent = m.indent;

    function newItem(indent, checked, resolvable, firstLine, lineNo) {
      return {
        indent: indent, checked: checked, resolvable: resolvable,
        bodyLines: [firstLine],
        startLine: lineNo, endLine: lineNo, children: [],
        // parts preserves the ORDER of text and nested items, so a reply can
        // sit half-way through a comment (an interjection) and render there
        parts: [{ lines: [firstLine], nos: [lineNo] }]
      };
    }

    function pushText(owner, text, lineNo, blanks) {
      var last = owner.parts[owner.parts.length - 1];
      if (!last || last.child) {
        last = { lines: [], nos: [] };
        owner.parts.push(last);
        blanks = 0; // blanks between a child and resumed text are separators
      }
      for (var b = 0; b < blanks; b++) {
        last.lines.push('');
        last.nos.push(-1);
      }
      last.lines.push(text);
      last.nos.push(lineNo);
    }

    var rootItem = newItem(rootIndent, m.checked, m.resolvable, m.text, start);
    var stack = [rootItem];
    var pendingBlanks = 0;
    var i = start + 1;
    var lastContent = start;
    var inFence = false; // fenced code inside a comment body: lines that look
                         // like checkbox items in there are NOT replies

    for (; i < lines.length; i++) {
      var line = lines[i];
      if (isBlank(line)) { pendingBlanks++; continue; }
      var ind = indentOf(line);
      if (!inFence && ind <= rootIndent) break;

      var im = !inFence && matchItemForm(line);
      // the timestamp (or marker) is what marks a nested line as a comment —
      // brackets alone are not enough, or a task list pasted into a body
      // would read as unauthored comments and get auto-stamped
      if (im && im.indent > rootIndent && isCommentText(im.text)) {
        var iind = im.indent;
        while (stack.length > 1 && stack[stack.length - 1].indent >= iind) stack.pop();
        var parent = stack[stack.length - 1];
        var child = newItem(iind, im.checked, im.resolvable, im.text, i);
        parent.children.push(child);
        parent.parts.push({ child: child });
        stack.push(child);
      } else {
        // continuation line: belongs to the deepest item shallower than it
        if (!inFence) {
          while (stack.length > 1 && stack[stack.length - 1].indent >= ind) stack.pop();
        }
        var owner = stack[stack.length - 1];
        for (var b2 = 0; b2 < pendingBlanks; b2++) owner.bodyLines.push('');
        var textLine = line.slice(Math.min(ind, owner.indent + 2));
        owner.bodyLines.push(textLine);
        pushText(owner, textLine, i, pendingBlanks);
        if (FENCE_RE.test(line)) inFence = !inFence;
      }
      pendingBlanks = 0;
      lastContent = i;
      for (var s = 0; s < stack.length; s++) stack[s].endLine = i;
    }

    finalizeItem(rootItem, true);
    return { item: rootItem, end: lastContent };
  }

  function finalizeItem(item, isRoot) {
    var raw = item.bodyLines.join('\n').replace(/\s+$/, '');
    item.seenBy = [];
    var seenM = (item.bodyLines[0] || '').match(SEEN_RE);
    if (seenM) {
      item.seenBy = seenM[1].split(',')
        .map(function (s2) { return s2.trim(); })
        .filter(function (s2) { return s2 !== ''; });
    }
    item.author = null;
    item.time = null;
    item.title = null;
    item.segments = [];
    var texts = [];
    var raws = [];
    var firstText = true;

    item.parts.forEach(function (part) {
      if (part.child) {
        finalizeItem(part.child, false);
        item.segments.push({ type: 'item', item: part.child });
        return;
      }
      // structural markers live on the item's FIRST line only — strip them
      // there and nowhere else, so a body can *talk about* `<!--seen:-->`
      // (e.g. in backticks) without the text vanishing
      var display = part.lines.join('\n').replace(/\s+$/, '').replace(/[ \t]+$/gm, '');
      if (firstText) {
        var dstrip = display.split('\n');
        dstrip[0] = dstrip[0].replace(MARKER_RE_G, '').replace(SEEN_RE_G, '').replace(/[ \t]+$/, '');
        display = dstrip.join('\n');
      }
      var raw2 = display;
      if (firstText) {
        firstText = false;
        var dl = display.split('\n');
        var a = parseAuthor(dl[0]);
        item.author = a ? a.author : null;
        if (item.author) {
          var tm = item.author.match(TIME_RE);
          if (tm) {
            // "(now)": a comment, but still unstamped — the stamper fills it
            item.time = tm[1] === 'now' ? null : tm[1];
            item.author = item.author.slice(0, tm.index).trim();
          }
        }
        display = a ? [a.rest].concat(dl.slice(1)).join('\n') : display;
        raw2 = display; // author prefix stripped, title line KEPT — edit source
        // thread title: a root comment whose body's ENTIRE first line is
        // bold ("**Title**") names the whole thread
        if (isRoot) {
          var bl = display.split('\n');
          var tt = bl[0].match(/^\*\*([^*].*?)\*\*\s*$/);
          if (tt) {
            item.title = tt[1].trim();
            display = bl.slice(1).join('\n');
          }
        }
      }
      display = display.replace(/^\n+/, '');
      raw2 = raw2.replace(/^\n+/, '');
      if (raw2.trim() !== '') raws.push(raw2);
      if (display.trim() !== '') {
        item.segments.push({ type: 'text', md: display, part: part });
        texts.push(display);
      }
    });

    item.bodyMd = texts.join('\n\n').replace(/\s+$/, '');
    // rawBody: what an editor should be prefilled with — the item's own text
    // minus author prefix and markers, title line included
    item.rawBody = raws.join('\n\n').replace(/\s+$/, '');
    item.hasMarker = MARKER_RE.test(raw);
    item.hash = hashText(normalize(raw));

    // tags: a reply that is nothing but tags is a reader tag on its parent
    // (bare); every other item owns the tags written in its text. An item's
    // effective tags are its own plus those of its bare-tag children, each
    // remembering who put it there — chips look alike, the tagger shows
    item.bare = !isRoot && isBareTags(item.rawBody);
    item.ownTags = item.bare ? [] : extractTags(item.rawBody);
    item.bareTags = item.bare ? extractTags(item.rawBody) : [];
    item.bareNegs = item.bare ? extractNegTags(item.rawBody) : [];
    item.bareEmoji = item.bare ? extractEmoji(item.rawBody) : [];
    var byTag = {};
    item.tags = [];
    var claim = function (t, author, authored) {
      var e = byTag[t];
      if (!e) {
        e = { tag: t, authored: false, by: [] };
        byTag[t] = e;
        item.tags.push(e);
      }
      if (authored) e.authored = true;
      else if (author && e.by.indexOf(author) === -1) e.by.push(author);
    };
    item.ownTags.forEach(function (t) { claim(t, item.author, true); });
    // a "-#tag" in a bare reply negates the tag no matter the order the
    // replies sit in: the entry stays (a struck chip shows who removed it)
    // but leaves the effective set that filters and counts are built from
    var negBy = {};
    item.children.forEach(function (c) {
      if (!c.bare) return;
      c.bareTags.forEach(function (t) { claim(t, c.author, false); });
      c.bareNegs.forEach(function (t) {
        var l = negBy[t] = negBy[t] || [];
        if (c.author && l.indexOf(c.author) === -1) l.push(c.author);
      });
    });
    item.tags.forEach(function (e) {
      if (negBy[e.tag]) { e.negated = true; e.negBy = negBy[e.tag]; }
    });
    // reactions: each distinct emoji, with everyone who gave it, in the order
    // they first appear — a chip per emoji, a count per chip
    var byEmoji = {};
    item.reactions = [];
    item.children.forEach(function (c) {
      if (!c.bare) return;
      c.bareEmoji.forEach(function (e) {
        var r = byEmoji[e];
        if (!r) {
          r = { emoji: e, by: [] };
          byEmoji[e] = r;
          item.reactions.push(r);
        }
        if (c.author && r.by.indexOf(c.author) === -1) r.by.push(c.author);
      });
    });
  }

  // the paragraphs of an item's own text (children excluded), each with a
  // content hash and the file line it ends on — anchors for interjections.
  // The first line is normalized the same way the renderer sees it (author
  // prefix and title line stripped), so DOM-side hashes match.
  function itemParagraphs(item) {
    var out = [];
    var firstText = true;
    item.parts.forEach(function (part) {
      if (part.child) return;
      var lines2 = part.lines.slice();
      var nos2 = part.nos.slice();
      if (firstText) {
        firstText = false;
        var a = parseAuthor(lines2[0].replace(MARKER_RE_G, '').replace(SEEN_RE_G, ''));
        if (a) lines2[0] = a.rest;
        if (item.title && lines2.length &&
            /^\*\*([^*].*?)\*\*\s*$/.test(lines2[0].replace(MARKER_RE_G, '').replace(SEEN_RE_G, '').trim())) {
          lines2.shift();
          nos2.shift();
        }
      }
      // fence-aware, mirroring mdChunks in the renderer: blank lines inside
      // a fenced code block do not end the paragraph, so a fence with empty
      // lines is ONE anchor whose lastNo is its closing line — an
      // interjection after it can never land inside the block
      var cur = null;
      var inFence = false;
      for (var i = 0; i < lines2.length; i++) {
        var t = lines2[i];
        if (FENCE_RE.test(t)) inFence = !inFence;
        if (!inFence && t.trim() === '') { cur = null; continue; }
        if (!cur) {
          cur = { text: t, lastNo: nos2[i] };
          out.push(cur);
        } else {
          cur.text += ' ' + t;
          if (nos2[i] >= 0) cur.lastNo = nos2[i];
        }
      }
    });
    out.forEach(function (p) { p.hash = hashText(normalize(p.text)); });
    return out;
  }

  // the list items among lines (fence-aware), each with its bullet indent,
  // the column its text starts at, and a hash of that text — the anchor a
  // comment between list items is placed by. nos maps each line to its
  // file line (or -1). The window hashes the bullets of a rendered chunk
  // the same way, so the two sides agree on which item is meant.
  var BULLET_RE = /^(\s*)([-*+]|\d+[.)])(\s+)(.*)$/;
  function listItemsIn(lines, nos) {
    var out = [];
    var inFence = false;
    for (var i = 0; i < lines.length; i++) {
      var l = lines[i];
      if (FENCE_RE.test(l)) { inFence = !inFence; continue; }
      if (inFence) continue;
      var m = l.match(BULLET_RE);
      if (!m) continue;
      out.push({
        no: nos ? nos[i] : i, indent: m[1].length,
        col: m[1].length + m[2].length + m[3].length,
        hash: hashText(normalize(m[4]))
      });
    }
    return out;
  }

  // the n-th list item with this hash, occurrences counted in order
  function pickListItem(list, hash, occ) {
    var hits = list.filter(function (x) { return x.hash === hash; });
    return hits[occ || 0] || null;
  }

  // the line after a list item's whole extent in the file: its wrapped
  // text, its sub-items and whatever comments already sit under it — the
  // point a new comment under that item lands at, after those
  function listItemEnd(lines, li, limit) {
    var lastNon = li.no;
    for (var j = li.no + 1; j < lines.length && j <= limit; j++) {
      if (isBlank(lines[j])) continue;
      if (indentOf(lines[j]) <= li.indent) break;
      lastNon = j;
    }
    return lastNon + 1;
  }

  // the bullets a list line sits under: the nearest preceding item at each
  // shallower indent, back to the list's first line. A list part that
  // resumes below a nested thread renders with these as invisible
  // ancestors, so its items keep their depth.
  function listChain(lines, from, start) {
    var chain = [];
    var cur = indentOf(lines[from]);
    for (var j = from - 1; j >= start && cur > 0; j--) {
      var m = lines[j].match(BULLET_RE);
      if (!m || m[1].length >= cur) continue;
      chain.unshift(m[1] + m[2] + m[3]);
      cur = m[1].length;
    }
    return chain;
  }

  // a thread root nested under an item of an ordinary document list: only
  // the explicit marker counts, so authored task logs stay plain lists
  function isNestedRoot(line) {
    var m = matchItemForm(line);
    return !!m && m.indent > 0 && MARKER_RE.test(m.text) && isCommentText(m.text);
  }

  function subtreeEnd(item) {
    var end = item.endLine;
    item.children.forEach(function (c) { end = Math.max(end, subtreeEnd(c)); });
    return end;
  }

  function flattenItems(item, out) {
    out.push(item);
    item.children.forEach(function (c) { flattenItems(c, out); });
    return out;
  }

  // ---- document parsing ------------------------------------------------

  // Returns { blocks: [...], items: [...] }.
  // Block: { type: 'heading'|'prose'|'thread', startLine, endLine, text,
  //          hash, level? (heading), thread? (root item) }
  function parse(text) {
    var lines = text.split('\n');
    var blocks = [];
    var n = lines.length;
    var i = 0;

    function pushBlock(type, start, end, extra) {
      var blockText = lines.slice(start, end + 1).join('\n');
      var b = {
        type: type, startLine: start, endLine: end,
        text: blockText, hash: hashText(normalize(blockText))
      };
      if (extra) for (var k in extra) b[k] = extra[k];
      blocks.push(b);
      return b;
    }

    while (i < n) {
      var line = lines[i];
      if (isBlank(line)) { i++; continue; }

      // fenced code block
      var fm = line.match(FENCE_RE);
      if (fm) {
        var fence = fm[1];
        var j = i + 1;
        while (j < n && lines[j].indexOf(fence) === -1) j++;
        pushBlock('prose', i, Math.min(j, n - 1));
        i = Math.min(j, n - 1) + 1;
        continue;
      }

      // heading
      var hm = line.match(HEADING_RE);
      if (hm) {
        pushBlock('heading', i, i, { level: hm[1].length, headingText: hm[2] });
        i++;
        continue;
      }

      // thread root (checkbox or plain form, same gating for both)
      var im = matchItemForm(line);
      if (im && im.indent === 0 && isThreadRootText(im.text)) {
        var t = parseItemTree(lines, i);
        pushBlock('thread', i, t.end, { thread: t.item });
        i = t.end + 1;
        continue;
      }

      // ordinary list (incl. non-thread task lists): consume the whole list
      // A thread nested under one of its items splits it: the list part
      // before, the thread, the part after — each part after the first
      // carries the bullets it sits under (chain), so it renders at depth.
      if (LIST_RE.test(line)) {
        var listStart = i;
        var segStart = i;
        var k2 = i;
        var last = i;
        var consumed = i;
        var pushPart = function (s, e) {
          while (s <= e && isBlank(lines[s])) s++;
          if (e < s) return;
          pushBlock('prose', s, e, s > listStart
            ? { listPart: true, chain: listChain(lines, s, listStart) }
            : { listPart: true });
        };
        while (k2 < n) {
          if (isBlank(lines[k2])) {
            // continue the list only if the next non-blank line is indented
            // or is another non-thread list item
            var p = k2;
            while (p < n && isBlank(lines[p])) p++;
            if (p >= n) break;
            var pin = indentOf(lines[p]);
            var pim = matchItemForm(lines[p]);
            if (pin > 0) { k2 = p; continue; }
            if (LIST_RE.test(lines[p]) && !(pim && isThreadRootText(pim.text))) { k2 = p; continue; }
            break;
          }
          if (k2 > listStart && isNestedRoot(lines[k2])) {
            pushPart(segStart, last);
            var nt = parseItemTree(lines, k2);
            pushBlock('thread', k2, nt.end, {
              thread: nt.item, nested: true, chain: listChain(lines, k2, listStart)
            });
            k2 = nt.end + 1;
            segStart = k2;
            last = nt.end;
            consumed = nt.end;
            continue;
          }
          last = k2;
          consumed = k2;
          k2++;
        }
        pushPart(segStart, last);
        i = consumed + 1;
        continue;
      }

      // paragraph / blockquote / table: consume until blank line or a
      // structural opener
      var j2 = i;
      while (j2 + 1 < n && !isBlank(lines[j2 + 1]) &&
             !HEADING_RE.test(lines[j2 + 1]) &&
             !FENCE_RE.test(lines[j2 + 1]) &&
             !LIST_RE.test(lines[j2 + 1])) {
        j2++;
      }
      pushBlock('prose', i, j2);
      i = j2 + 1;
    }

    var items = [];
    blocks.forEach(function (b) {
      if (b.type === 'thread') flattenItems(b.thread, items);
    });
    return { blocks: blocks, items: items, lines: lines };
  }

  // ---- rendering helpers -----------------------------------------------

  function findByHash(list, hash, occ) {
    var matches = list.filter(function (x) { return x.hash === hash; });
    if (!matches.length) return null;
    if (typeof occ === 'number' && occ < matches.length) return matches[occ];
    return matches[0];
  }

  function occurrenceOf(list, entry) {
    var occ = 0;
    for (var i = 0; i < list.length; i++) {
      if (list[i] === entry) return occ;
      if (list[i].hash === entry.hash) occ++;
    }
    return 0;
  }

  // ---- serialisation of new comments -----------------------------------

  // withMarker: only thread ROOTS carry the sentinel — replies are replies
  // by structure and stay clean.
  // opener: true writes a resolvable checkbox item "- [ ] ..."; false writes
  // a plain item "- ...". Defaults to true (checkbox) for back-compat.
  function commentLines(indent, checked, author, text, time, withMarker, opener) {
    if (opener === undefined) opener = true;
    var sp = new Array(indent + 1).join(' ');
    var spc = new Array(indent + 3).join(' ');
    var parts = text.replace(/\r\n/g, '\n').replace(/\s+$/, '').split('\n');
    var signed = author + (time ? ' (' + time + ')' : '');
    var bullet = opener ? '- [' + (checked ? 'x' : ' ') + '] ' : '- ';
    // A first line that is blank, opens a fence or starts its own list item
    // cannot sit inline after "Author:" — the whole body moves to
    // continuation lines and the item line ends at the colon (the parser
    // accepts that form when the prefix carries a timestamp).
    var inline = parts[0];
    var shunt = time && (inline.trim() === '' || FENCE_RE.test(inline) || LIST_RE.test(inline));
    var out = [sp + bullet + signed + ':' + (shunt ? '' : ' ' + inline) +
      (withMarker ? ' ' + MARKER : '')];
    // a body that opens with a fence gets a blank line under the prefix, so
    // the block stands on its own in every markdown reader
    if (shunt && FENCE_RE.test(inline)) out.push('');
    for (var i = shunt ? 0 : 1; i < parts.length; i++) {
      out.push(parts[i].trim() === '' ? '' : spc + parts[i]);
    }
    return out;
  }

  // ---- operations -------------------------------------------------------

  // op = { type:'resolve', hash, occ, resolved }   (resolvable items only)
  //    | { type:'toggle',  hash, occ, checked }    (alias of 'resolve')
  //    | { type:'seen',    hash, occ, reader, on } (add/remove seen marker)
  //    | { type:'reply',   parentHash, occ, author, text, opener? }
  //    | { type:'add',     blockHash, occ, sectionHash, author, text, atEnd?, opener? }
  //    | { type:'edit',    hash, occ, text }        (rewrite an item's body text)
  //    | { type:'delete',  hash, occ }              (remove an item + its subtree)
  //
  // reply: opener falsy writes a plain "- " item; true writes a checkbox.
  // add: opener defaults TRUE (thread roots are resolvable by default)
  //      unless op.opener === false.
  //
  // Returns { text, results: [{op, ok, reason?}] }. Ops are applied one at a
  // time against a re-parse, so line numbers stay valid.
  function freeStamp(items, time) {
    var m = /^(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2}):(\d{2})$/.exec(time);
    if (!m) return time;
    var taken = {};
    items.forEach(function (it) { if (it.time) taken[it.time] = true; });
    var d = new Date(+m[1], m[2] - 1, +m[3], +m[4], +m[5], +m[6]);
    var p = function (n) { return String(n).padStart(2, '0'); };
    var t = time;
    while (taken[t]) {
      d = new Date(d.getTime() + 1000);
      t = d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) +
        ' ' + p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds());
    }
    return t;
  }

  function applyOps(text, ops) {
    var results = [];
    for (var i = 0; i < ops.length; i++) {
      var op = ops[i];
      var doc = parse(text);
      var lines = doc.lines;
      var r = { op: op, ok: false };

      // a stamp is the comment's identity: the window picked it against its
      // own, possibly stale copy, and a remark reply may have taken that second
      // since — move on to the next free second of the text being written
      if (op.time && (op.type === 'stamp' || op.type === 'reply' || op.type === 'add')) {
        op.time = freeStamp(doc.items, op.time);
      }

      if (op.type === 'stamp') {
        // normalize a hand-typed comment: add missing author and/or timestamp
        var sit = findByHash(doc.items, op.hash, op.occ);
        if (!sit) { r.reason = 'comment not found'; results.push(r); continue; }
        var slm = lines[sit.startLine].match(/^(\s*- (?:\[[ xX]\] )?)(.*)$/);
        var srest = slm[2];
        var newRest;
        if (op.author) {
          newRest = op.author + ' (' + op.time + '): ' + srest;
        } else {
          var am = srest.match(/^(.{1,48}?):\s*/);
          if (!am) { r.reason = 'no author prefix to stamp'; results.push(r); continue; }
          // a "(now)" placeholder gives way to the real stamp
          var sname = am[1].replace(/\s*\(now\)$/, '');
          newRest = sname + ' (' + op.time + '): ' + srest.slice(am[0].length);
        }
        lines[sit.startLine] = slm[1] + newRest;
        text = lines.join('\n');
        r.ok = true;

      } else if (op.type === 'toggle' || op.type === 'resolve') {
        var item = findByHash(doc.items, op.hash, op.occ);
        if (!item) { r.reason = 'comment not found in the current file'; results.push(r); continue; }
        if (!item.resolvable) { r.reason = 'comment is not resolvable (plain item, no checkbox)'; results.push(r); continue; }
        var want = op.type === 'resolve' ? op.resolved : op.checked;
        var lm = lines[item.startLine].match(ITEM_RE);
        lines[item.startLine] = lm[1] + '- [' + (want ? 'x' : ' ') + '] ' + lm[3];
        text = lines.join('\n');
        r.ok = true;

      } else if (op.type === 'seen') {
        var sit2 = findByHash(doc.items, op.hash, op.occ);
        if (!sit2) { r.reason = 'comment not found in the current file'; results.push(r); continue; }
        var ln0 = lines[sit2.startLine];
        var sm2 = ln0.match(SEEN_RE);
        var readers = sm2 ? sm2[1].split(',')
          .map(function (x) { return x.trim(); })
          .filter(function (x) { return x !== ''; }) : [];
        var ri = readers.indexOf(op.reader);
        if (op.on && ri === -1) readers.push(op.reader);
        else if (!op.on && ri !== -1) readers.splice(ri, 1);
        var ln1;
        if (readers.length === 0) {
          ln1 = sm2 ? ln0.replace(SEEN_STRIP_RE, '').replace(/[ \t]+$/, '') : ln0;
        } else {
          var tag = '<!--seen:' + readers.join(',') + '-->';
          ln1 = sm2 ? ln0.replace(SEEN_RE, tag) : ln0.replace(/[ \t]+$/, '') + ' ' + tag;
        }
        lines[sit2.startLine] = ln1;
        text = lines.join('\n');
        r.ok = true;

      } else if (op.type === 'reply') {
        var parent = findByHash(doc.items, op.parentHash, op.occ);
        if (!parent) { r.reason = 'the comment being replied to is gone from the file'; results.push(r); continue; }
        var insertAt = subtreeEnd(parent) + 1;
        var replyIndent = parent.indent + 2;
        if (op.afterLi) {
          // under one item of a list in the parent's text: nested at that
          // item's text column, after its sub-items and the comments
          // already under it
          var own = [], ownNos = [];
          parent.parts.forEach(function (pt) {
            if (pt.child) return;
            pt.nos.forEach(function (no) {
              if (no > parent.startLine) { own.push(lines[no]); ownNos.push(no); }
            });
          });
          var oli = pickListItem(listItemsIn(own, ownNos), op.afterLi, op.afterLiOcc);
          if (!oli) { r.reason = 'the list item this comment was placed under is gone from the comment'; results.push(r); continue; }
          insertAt = listItemEnd(lines, oli, subtreeEnd(parent));
          replyIndent = oli.col;
        } else if (op.afterPara) {
          // interjection: anchor the reply right after a specific paragraph
          // INSIDE the parent comment instead of after its whole subtree
          var paras = itemParagraphs(parent).filter(function (p) { return p.hash === op.afterPara; });
          var target = paras[op.afterParaOcc || 0] || paras[0];
          if (target && target.lastNo >= 0) {
            insertAt = target.lastNo + 1;
            // interjections already sitting at this point keep their order:
            // the new one goes after the last of them, not between the
            // paragraph and the first
            var moved = true;
            while (moved) {
              moved = false;
              for (var ci = 0; ci < parent.children.length; ci++) {
                var ch = parent.children[ci];
                var gapOk = ch.startLine === insertAt || (ch.startLine === insertAt + 1 && isBlank(lines[insertAt]));
                if (gapOk) { insertAt = subtreeEnd(ch) + 1; moved = true; break; }
              }
            }
          }
        }
        var newLines = [''].concat(commentLines(replyIndent, false, op.author, op.text, op.time, false, !!op.opener));
        // the list resumes right under it: a blank line keeps the two apart
        if (op.afterLi && insertAt < lines.length && !isBlank(lines[insertAt])) newLines.push('');
        Array.prototype.splice.apply(lines, [insertAt, 0].concat(newLines));
        text = lines.join('\n');
        r.ok = true;

      } else if (op.type === 'edit') {
        // rewrites the item's own body TEXT wholesale, keeping the bullet
        // form ("- " / "- [ ]" / "- [x]"), the author prefix incl. its
        // timestamp, and the first-line <!--thread-->/<!--rv-->/<!--seen-->
        // markers. op.hash is the PRE-edit content hash — the doc is
        // re-parsed per op, so it still resolves here; the hash changes
        // only in the text this op produces. Interjections: the item's text
        // may be interleaved with child items; the new body is written as
        // ONE contiguous block right after the prefix line and all children
        // are kept (verbatim) after it — interleaved placement is
        // intentionally not reconstructed.
        var eit = findByHash(doc.items, op.hash, op.occ);
        if (!eit) { r.reason = 'comment not found in the current file'; results.push(r); continue; }
        var estart = eit.startLine, eend = subtreeEnd(eit);
        var eln = lines[estart];
        var thrM = (eln.match(MARKER_RE) || [''])[0];
        var seenTag = (eln.match(SEEN_RE) || [''])[0];
        eln = eln.replace(MARKER_RE_G, '').replace(SEEN_RE_G, '').replace(/[ \t]+$/, '');
        var ebm = eln.match(/^(\s*- (?:\[[ xX]\] )?)(.*)$/);
        // op.opener (optional) rewrites the item's FORM: true gives it a
        // checkbox (keeping an existing checked state), false strips it
        if (op.opener !== undefined) {
          var eind2 = new Array(eit.indent + 1).join(' ');
          ebm[1] = op.opener
            ? eind2 + '- [' + (eit.resolvable && eit.checked ? 'x' : ' ') + '] '
            : eind2 + '- ';
        }
        var ea = parseAuthor(ebm[2]);
        var espc = new Array(eit.indent + 3).join(' ');
        var ebody = op.text.replace(/\r\n/g, '\n').replace(/\s+$/, '').split('\n');
        // same rule a fresh comment follows: a body that opens with a fence,
        // a list item or a blank line cannot sit inline after "Author:" —
        // an inline fence would open at the prefix and close at the body
        // indent, which no markdown reader can pair up. Needs the
        // timestamped prefix, the only form recognized with an empty rest.
        var eshunt = !!ea && TIME_RE.test(ea.author) &&
          (ebody[0].trim() === '' || FENCE_RE.test(ebody[0]) || LIST_RE.test(ebody[0]));
        var esign = ea ? ea.author + ':' : '';
        var eout = [ebm[1] + esign + (eshunt ? '' : (esign ? ' ' : '') + ebody[0]) +
          (thrM ? ' ' + thrM : '') + (seenTag ? ' ' + seenTag : '')];
        if (eshunt && FENCE_RE.test(ebody[0])) eout.push('');
        for (var el2 = eshunt ? 0 : 1; el2 < ebody.length; el2++) {
          eout.push(ebody[el2].trim() === '' ? '' : espc + ebody[el2]);
        }
        eit.children.forEach(function (c) {
          eout.push('');
          for (var cl = c.startLine; cl <= subtreeEnd(c); cl++) eout.push(lines[cl]);
        });
        Array.prototype.splice.apply(lines, [estart, eend - estart + 1].concat(eout));
        text = lines.join('\n');
        r.ok = true;

      } else if (op.type === 'add') {
        var insertLine = -1;
        var anchor = null;
        var addIndent = 0; // a thread under a list item sits at its text column
        if (op.afterThreadHash) {
          // insert directly after a specific thread (the between-threads
          // seam). Anchored by the thread's ROOT ITEM hash — stable across
          // replies and seen-changes, unlike the block hash which covers
          // the whole subtree. A sibling of a thread nested in a list
          // nests there too, or it would cut the list in two.
          var tri = findByHash(doc.items, op.afterThreadHash, op.occ || 0);
          if (tri && !tri.parent) {
            insertLine = subtreeEnd(tri) + 1;
            addIndent = tri.indent;
          }
        }
        if (insertLine < 0 && op.blockHash) {
          anchor = findByHash(doc.blocks.filter(function (b) { return b.type !== 'thread'; }), op.blockHash, op.occ);
        }
        if (anchor && op.afterLi) {
          // under one item of a document list
          var bnos = [];
          for (var bl = anchor.startLine; bl <= anchor.endLine; bl++) bnos.push(bl);
          var dli = pickListItem(listItemsIn(lines.slice(anchor.startLine, anchor.endLine + 1), bnos), op.afterLi, op.afterLiOcc);
          if (!dli) { r.reason = 'the list item this thread was placed under is gone from the file'; results.push(r); continue; }
          insertLine = listItemEnd(lines, dli, lines.length);
          addIndent = dli.col;
        } else if (anchor) {
          // insert after the anchor block and any thread cluster already
          // attached to it — for a list, after the whole list, whatever
          // threads are nested in it
          var bi = doc.blocks.indexOf(anchor);
          while (bi + 1 < doc.blocks.length &&
                 (doc.blocks[bi + 1].type === 'thread' || doc.blocks[bi + 1].chain)) bi++;
          insertLine = doc.blocks[bi].endLine + 1;
        } else if (insertLine < 0 && op.sectionHash) {
          var sec = findByHash(doc.blocks.filter(function (b) { return b.type === 'heading'; }), op.sectionHash, 0);
          if (sec) {
            var si = doc.blocks.indexOf(sec);
            var endBlock = sec;
            for (var bj = si + 1; bj < doc.blocks.length; bj++) {
              if (doc.blocks[bj].type === 'heading' && doc.blocks[bj].level <= sec.level) break;
              endBlock = doc.blocks[bj];
            }
            insertLine = endBlock.endLine + 1;
          }
        }
        if (insertLine < 0 && op.atEnd) {
          insertLine = lines.length;
          while (insertLine > 0 && isBlank(lines[insertLine - 1])) insertLine--;
        }
        if (insertLine < 0) { r.reason = 'the paragraph this comment was attached to is gone from the file'; results.push(r); continue; }
        var nl = [''].concat(commentLines(addIndent, false, op.author, op.text, op.time, true, op.opener !== false));
        if (op.extra) nl[1] += ' ' + op.extra; // e.g. a DM's <!--to:sid--> address, first line only
        if (addIndent && insertLine < lines.length && !isBlank(lines[insertLine])) nl.push('');
        Array.prototype.splice.apply(lines, [insertLine, 0].concat(nl));
        text = lines.join('\n');
        r.ok = true;

      } else if (op.type === 'move') {
        // relocate a whole thread block (root + subtree) next to another
        // thread: before its block (op.before true) or after it. Both are
        // ROOT items — reordering siblings and moving into another anchor
        // group are the same operation, the position says it all
        var mit = findByHash(doc.items, op.hash, op.occ);
        if (!mit || mit.parent) { r.reason = 'the thread being moved is gone from the file'; results.push(r); continue; }
        var ref = findByHash(doc.items, op.refHash, op.refOcc || 0);
        if (!ref || ref.parent) { r.reason = 'the drop target is gone from the file'; results.push(r); continue; }
        if (mit === ref) { r.ok = true; results.push(r); continue; }
        var ms = mit.startLine, me = subtreeEnd(mit);
        // the thread takes the indent of the one it lands beside: into or
        // out of a list, or from one list item's depth to another's
        var shift = ref.indent - mit.indent;
        var block = lines.slice(ms, me + 1).map(function (l) {
          if (isBlank(l) || !shift) return l;
          return shift > 0 ? new Array(shift + 1).join(' ') + l : l.slice(Math.min(-shift, indentOf(l)));
        });
        // swallow the blank line that separated it, as delete does
        var rs = ms;
        if (rs > 0 && isBlank(lines[rs - 1]) && (me + 1 >= lines.length || isBlank(lines[me + 1]))) rs--;
        var removedLen = me - rs + 1;
        var insertAt = op.before ? ref.startLine : subtreeEnd(ref) + 1;
        lines.splice(rs, removedLen);
        if (insertAt > rs) insertAt -= removedLen;
        var ins = block;
        if (insertAt > 0 && !isBlank(lines[insertAt - 1])) ins = [''].concat(ins);
        if (op.before || (insertAt < lines.length && !isBlank(lines[insertAt]))) ins = ins.concat(['']);
        Array.prototype.splice.apply(lines, [insertAt, 0].concat(ins));
        text = lines.join('\n');
        r.ok = true;

      } else if (op.type === 'delete') {
        // removes the item and its whole subtree (replies, interjections);
        // hash/occ resolve against the current file, so a reply that landed
        // under it meanwhile is still inside the span and goes with it —
        // the caller has confirmed the count on fresh content
        var dit = findByHash(doc.items, op.hash, op.occ);
        if (!dit) { r.reason = 'comment not found in the current file'; results.push(r); continue; }
        var dstart = dit.startLine, dend = subtreeEnd(dit);
        // swallow the blank line that separated it from what came before,
        // so two blanks don't meet
        if (dstart > 0 && isBlank(lines[dstart - 1]) && (dend + 1 >= lines.length || isBlank(lines[dend + 1]))) dstart--;
        lines.splice(dstart, dend - dstart + 1);
        text = lines.join('\n');
        r.ok = true;

      } else {
        r.reason = 'unknown operation';
      }
      results.push(r);
    }
    return { text: text, results: results };
  }

  return {
    parse: parse,
    applyOps: applyOps,
    hashText: hashText,
    normalize: normalize,
    occurrenceOf: occurrenceOf,
    subtreeEnd: subtreeEnd,
    itemParagraphs: itemParagraphs,
    listItemsIn: listItemsIn,
    extractTags: extractTags,
    extractNegTags: extractNegTags,
    extractEmoji: extractEmoji,
    isBareTags: isBareTags,
    MARKER: MARKER
  };
});
