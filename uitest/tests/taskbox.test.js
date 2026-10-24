// markdown task-list boxes tick the line in the file, in prose and inside
// a comment's body, and nothing else moves
const { assert } = require('../helpers');

module.exports = async ctx => {
  const doc = ctx.fixture('taskbox.md', [
    '# Plan',
    '',
    '- [ ] buy milk',
    '- [x] call Bob',
    '',
    '- [ ] Me (2026-10-16 09:00:00): **Todo** <!--thread-->',
    '  first part',
    '',
    '  - [ ] review the PR',
    '',
  ].join('\n'));
  const page = await ctx.open(doc);
  await page.waitForSelector('#doc input.taskbox', { timeout: 4000 });
  const boxes = page.locator('#doc input.taskbox');
  assert(await boxes.count() === 3, 'three task boxes are wired, got ' + await boxes.count());

  await boxes.nth(0).click();
  await page.waitForFunction(() => S.doc.content.includes('- [x] buy milk'), null, { timeout: 4000 });
  let s = ctx.read(doc);
  assert(s.includes('- [x] buy milk'), 'the prose box is ticked in the file');
  assert(s.includes('- [x] call Bob'), 'the other prose box is untouched');

  // the thread may be folded: the box is wired all the same
  await page.evaluate(() => document.querySelectorAll('#doc input.taskbox')[2].click());
  await page.waitForFunction(() => S.doc.content.includes('  - [x] review the PR'), null, { timeout: 4000 });
  s = ctx.read(doc);
  assert(s.includes('  - [x] review the PR'), 'the box in the comment body is ticked in the file');
  assert(s.includes('- [ ] Me (2026-10-16 09:00:00): **Todo** <!--thread-->'), 'the thread stays open');
  assert(page.errors.length === 0, 'no page errors: ' + page.errors.join('; '));
  await page.close();
};
