'use strict';

// ---------------------------------------------------------------------------
// link patterns: text matching a user's regex is shown as a link, in the
// render only — the markdown file never changes. A rule is
//   { name, pattern, url, example }
// where url may hold placeholders: $0 (the whole match), $1..$9 (groups),
// ${name} (a named group), $$ (a literal $). A url without a scheme gets
// https://. Shared by the document view and the settings page.
// ---------------------------------------------------------------------------
(function (root) {
  // compile once per rule set; a bad pattern carries its error instead of a
  // regex, so the settings page can say what is wrong and the render skips it
  function compile(rules) {
    return (rules || []).map(r => {
      const out = { name: r.name || '', url: r.url || '', re: null, error: '' };
      if (!r.pattern) { out.error = 'no pattern'; return out; }
      if (!r.url) { out.error = 'no link'; return out; }
      try { out.re = new RegExp(r.pattern, 'gu'); } catch (e) { out.error = e.message; }
      return out;
    });
  }

  // the link for one match: placeholders filled in, a scheme added when
  // missing, and only web and mail links let through
  function expand(url, m) {
    const groups = m.groups || {};
    const s = url.replace(/\$(\$|\d|\{([A-Za-z_][A-Za-z0-9_]*)\})/g, (all, k, name) => {
      if (k === '$') return '$';
      if (name !== undefined) return groups[name] !== undefined ? groups[name] : '';
      return m[+k] !== undefined ? m[+k] : '';
    });
    return toHref(s);
  }
  function toHref(s) {
    s = s.trim();
    if (!/^[a-z][a-z0-9+.-]*:/i.test(s)) s = 'https://' + s.replace(/^\/+/, '');
    return /^(https?|mailto):/i.test(s) ? s : '';
  }

  // the matches in one text: earliest first, an earlier rule winning a tie,
  // never overlapping, never empty
  function matches(text, compiled) {
    const found = [];
    for (const c of compiled) {
      if (!c.re) continue;
      c.re.lastIndex = 0;
      let m;
      while ((m = c.re.exec(text))) {
        if (!m[0]) { c.re.lastIndex++; continue; }
        const href = expand(c.url, m);
        if (href) found.push({ start: m.index, end: m.index + m[0].length, text: m[0], href, rule: c.name });
      }
    }
    found.sort((a, b) => a.start - b.start);
    const out = [];
    let end = 0;
    for (const f of found) {
      if (f.start < end) continue;
      out.push(f);
      end = f.end;
    }
    return out;
  }

  // rewrite the text nodes under rootNode in place; links, code and
  // diagrams keep their text as it is
  function apply(rootNode, compiled) {
    if (!compiled || !compiled.some(c => c.re)) return;
    const doc = rootNode.ownerDocument || rootNode;
    const walker = doc.createTreeWalker(rootNode, 4 /* NodeFilter.SHOW_TEXT */);
    const work = [];
    while (walker.nextNode()) {
      const n = walker.currentNode;
      if (n.parentElement && n.parentElement.closest('a, code, pre, .mermaid-diagram')) continue;
      const ms = matches(n.nodeValue, compiled);
      if (ms.length) work.push([n, ms]);
    }
    for (const [n, ms] of work) {
      const s = n.nodeValue;
      const frag = doc.createDocumentFragment();
      let last = 0;
      for (const m of ms) {
        frag.appendChild(doc.createTextNode(s.slice(last, m.start)));
        const a = doc.createElement('a');
        a.href = m.href;
        a.textContent = m.text;
        a.className = 'plink';
        a.title = m.href;
        frag.appendChild(a);
        last = m.end;
      }
      frag.appendChild(doc.createTextNode(s.slice(last)));
      n.parentNode.replaceChild(frag, n);
    }
  }

  const api = { compile, expand, toHref, matches, apply };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  else root.RvLinks = api;
})(this);
