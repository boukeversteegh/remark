// selecting a comment's text across its "— insert comment —" seams copies
// the text only: the seam labels are generated content, still shown on hover
const { assert } = require('../helpers');

module.exports = async ctx => {
  const doc = ctx.fixture('copy-no-seams.md', [
    '# Copy',
    '',
    '- [ ] Alice (2026-09-01 10:00:00): **Copy me** <!--thread-->',
    '  first paragraph',
    '',
    '  second paragraph',
    '',
    '  - a list item',
    '  - another item',
    '',
  ].join('\n'));
  const page = await ctx.open(doc);
  const r = await page.evaluate(() => {
    const root = document.getElementById('r20260901100000');
    const paras = root.querySelectorAll('.cpara');
    const range = document.createRange();
    range.setStartBefore(paras[0]);
    range.setEndAfter(paras[paras.length - 1]);
    const sel = getSelection();
    sel.removeAllRanges();
    sel.addRange(range);
    const label = root.querySelector('.igap .iglabel');
    return {
      text: sel.toString(),
      seams: root.querySelectorAll('.igap').length,
      shown: label ? getComputedStyle(label, '::after').content : '',
    };
  });
  assert(r.seams >= 2, 'the comment has seams between its paragraphs: ' + r.seams);
  assert(r.text.includes('first paragraph') && r.text.includes('another item'), 'the selection holds the text: ' + JSON.stringify(r.text));
  assert(!/insert/.test(r.text), 'no seam label in the copied text: ' + JSON.stringify(r.text));
  assert(r.shown.includes('insert comment'), 'the label still renders: ' + r.shown);
  await page.close();
};
