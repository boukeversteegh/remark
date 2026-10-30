// A stamp is a comment's identity. The window picks it against its own copy
// of the file; applyOps moves it to the next free second of the text it
// actually writes, so a comment written in the same second by remark reply
// (or a "(now)" placeholder stamped in that second) never shares it.
const P = require('../ui/parser.js');

let passed = 0, failed = 0;
function ok(cond, name) {
  if (cond) { passed++; console.log('ok   ' + name); }
  else { failed++; console.log('FAIL ' + name); }
}
function times(text) {
  return P.parse(text).items.map(it => it.time);
}

const t = [
  '- [ ] Bouke (2026-10-30 12:00:00): **Root** <!--thread-->',
  '  question',
  '',
  '  - EDU10196 (2026-10-30 12:16:43): written by remark reply',
  '',
  '  - EDU10196 (2026-10-30 12:16:44): and one more',
].join('\n');
const root = P.parse(t).items[0];

{
  const a = P.applyOps(t, [{ type: 'reply', parentHash: root.hash, occ: 0, author: 'Bouke',
    text: 'same second', time: '2026-10-30 12:16:43' }]);
  ok(a.results[0].ok, 'reply applied');
  const ts = times(a.text);
  ok(ts.includes('2026-10-30 12:16:45'), 'taken seconds skipped: ' + ts.join(', '));
  ok(new Set(ts).size === ts.length, 'every stamp unique');
  ok(a.results[0].op.time === '2026-10-30 12:16:45', 'the op reports the stamp it wrote');
}

{
  const withNow = t + '\n\n  - Bouke (now): placeholder\n';
  const ph = P.parse(withNow).items.find(it => !it.time);
  const a = P.applyOps(withNow, [{ type: 'stamp', hash: ph.hash, occ: ph.occ, time: '2026-10-30 12:16:44' }]);
  ok(a.results[0].ok, 'stamp applied');
  const ts = times(a.text);
  ok(new Set(ts).size === ts.length && ts.includes('2026-10-30 12:16:45'),
     'a placeholder stamped in a taken second moves on: ' + ts.join(', '));
}

{
  const a = P.applyOps(t, [{ type: 'reply', parentHash: root.hash, occ: 0, author: 'Bouke',
    text: 'free second', time: '2026-10-30 12:20:00' }]);
  ok(times(a.text).includes('2026-10-30 12:20:00'), 'a free second is kept');
}

console.log('\n' + passed + ' passed, ' + failed + ' failed');
if (failed) process.exit(1);
