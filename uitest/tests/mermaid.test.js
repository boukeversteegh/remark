// ```mermaid fences are drawn as diagrams, in the document and in comments;
// the code stays behind a source toggle, and a diagram that does not parse
// shows its code with the error
const { assert, assertEq } = require('../helpers');

module.exports = async ctx => {
  const doc = ctx.fixture('mermaid.md', [
    '# Diagrams',
    '',
    '```mermaid',
    'graph TD',
    '  A[Start] --> B[Done]',
    '```',
    '',
    '- [ ] Alice (2026-09-01 10:00:00): **Flow** <!--thread-->',
    '  how it goes:',
    '',
    '  ```mermaid',
    '  sequenceDiagram',
    '    Alice->>Bob: hi',
    '  ```',
    '',
    '  - Bob (2026-09-01 10:01:00): broken one',
    '',
    '    ```mermaid',
    '    graph TD',
    '      A --> (((',
    '    ```',
    '',
  ].join('\n'));
  const page = await ctx.open(doc);
  await page.waitForFunction(() =>
    document.querySelectorAll('.mermaid-diagram svg').length >= 2 &&
    document.querySelectorAll('.mermaid-diagram.failed').length >= 1, { timeout: 15000 });
  const r = await page.evaluate(() => {
    const figs = [...document.querySelectorAll('.mermaid-diagram')];
    const ok = figs.filter(f => f.querySelector('svg'));
    const docFig = ok.find(f => !f.closest('.citem'));
    const src = docFig.nextElementSibling;
    const before = getComputedStyle(src).display;
    docFig.querySelector('.mermaid-toggle').click();
    const after = getComputedStyle(src).display;
    const failed = document.querySelector('.mermaid-diagram.failed');
    return {
      drawn: ok.length,
      inComment: ok.some(f => f.closest('.citem')),
      text: docFig.querySelector('svg').textContent,
      srcHidden: before, srcShown: after,
      srcText: src.textContent,
      failedMsg: failed.textContent,
      failedSrcShown: getComputedStyle(failed.nextElementSibling).display,
      stray: [...document.body.children].filter(e => /Syntax error/.test(e.textContent) && !e.querySelector('#doc')).length,
    };
  });
  assertEq(r.drawn, 2, 'two diagrams drawn');
  assert(r.inComment, 'the comment\'s diagram is drawn');
  assert(r.text.includes('Start') && r.text.includes('Done'), 'the document diagram holds its nodes: ' + r.text);
  assertEq(r.srcHidden, 'none', 'the source is hidden under the diagram');
  assert(r.srcShown !== 'none', 'the toggle shows the source');
  assert(r.srcText.includes('A[Start] --> B[Done]'), 'the source is the fence: ' + r.srcText);
  assert(/diagram error/.test(r.failedMsg), 'a broken diagram says so: ' + r.failedMsg);
  assert(r.failedSrcShown !== 'none', 'a broken diagram shows its code');
  assertEq(r.stray, 0, 'no error graphic left in the page body');
  await page.close();
};
