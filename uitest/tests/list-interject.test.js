// a comment between list items: in a comment's own list it nests under the
// chosen bullet and renders inside that bullet, the list flowing on; in a
// document list a new thread nests under the bullet the same way
const { assert, assertEq } = require('../helpers');

module.exports = async ctx => {
  const doc = ctx.fixture('list-interject.md', [
    '# Lists',
    '',
    'Steps:',
    '',
    '- alpha',
    '  - alpha.sub',
    '- beta',
    '- gamma',
    '',
    '- [ ] Alice (2026-09-01 10:00:00): **Plan** <!--thread-->',
    '  points:',
    '',
    '  1. first',
    '     - first.sub',
    '  2. second',
    '  3. third',
    '',
    '  done.',
    '',
  ].join('\n'));
  const page = await ctx.open(doc);
  const send = async (sel, text) => {
    await page.waitForSelector(sel + ' textarea', { timeout: 4000 });
    await page.fill(sel + ' textarea', text);
    await page.press(sel + ' textarea', 'Control+Enter');
    await page.waitForTimeout(900);
  };

  // --- a comment's own list: under "first", after its sub-item
  await page.evaluate(() => {
    const li = [...document.querySelectorAll('#r20260901100000 .cbody li')].find(l => l.textContent.startsWith('first'));
    li.querySelector(':scope > .liadd').click();
  });
  await send('#r20260901100000 li > .editor', 'about the first point');
  let md = ctx.read(doc);
  const ls = md.split('\n');
  const at = ls.findIndex(l => l.includes('about the first point'));
  assert(at > 0, 'comment written:\n' + md);
  assertEq(ls[at].match(/^ */)[0].length, 5, 'nested at the bullet text column');
  assert(md.indexOf('first.sub') < md.indexOf('about the first point') &&
    md.indexOf('about the first point') < md.indexOf('2. second'), 'between the item and the next one:\n' + md);
  let r = await page.evaluate(() => {
    const root = document.getElementById('r20260901100000');
    const ols = root.querySelectorAll(':scope > .cbody ol');
    const first = [...root.querySelectorAll('li')].find(l => l.textContent.startsWith('first'));
    return {
      lists: ols.length,
      items: ols.length ? ols[0].children.length : 0,
      hung: !!(first && first.querySelector(':scope > .licard .citem')),
    };
  });
  assertEq(r.lists, 1, 'the numbered list stays one list');
  assertEq(r.items, 3, 'all three points in it');
  assert(r.hung, 'the comment renders inside the first point');

  // --- a document list: a new thread under "alpha"
  await page.evaluate(() => {
    const li = [...document.querySelectorAll('#doc .block li')].find(l => l.textContent.startsWith('alpha'));
    li.querySelector(':scope > .liadd').click();
  });
  await send('#doc .block li > .editor', 'why alpha first?');
  md = ctx.read(doc);
  const dl = md.split('\n');
  const dat = dl.findIndex(l => l.includes('why alpha first?'));
  assert(dat > 0 && /^ {2}- \[ \] /.test(dl[dat]) && dl[dat].includes('<!--thread-->'), 'thread root at the bullet text column:\n' + md);
  assert(md.indexOf('alpha.sub') < md.indexOf('why alpha first?') &&
    md.indexOf('why alpha first?') < md.indexOf('- beta'), 'between alpha and beta:\n' + md);
  r = await page.evaluate(() => {
    const card = [...document.querySelectorAll('#doc .thread')].find(t => t.textContent.includes('why alpha first?'));
    const blocks = [...document.querySelectorAll('#doc .block')];
    const before = blocks.find(b => b.textContent.includes('alpha.sub'));
    const after = blocks.find(b => b.textContent.includes('beta'));
    const beta = after && [...after.querySelectorAll('li')].find(l => l.textContent.startsWith('beta'));
    const alpha = before && [...before.querySelectorAll('li')].find(l => l.textContent.startsWith('alpha'));
    return {
      card: !!card,
      inlist: !!card && card.closest('.twrap').classList.contains('inlist'),
      order: !!(card && before && after) && !!(before.compareDocumentPosition(card) & 4) && !!(card.compareDocumentPosition(after) & 4),
      betaLeft: beta ? Math.round(beta.getBoundingClientRect().left) : -1,
      alphaLeft: alpha ? Math.round(alpha.getBoundingClientRect().left) : -2,
    };
  });
  assert(r.card && r.inlist, 'the thread renders as a nested card');
  assert(r.order, 'between the two halves of the list');
  assertEq(r.betaLeft, r.alphaLeft, 'the list resumes at the same depth');
  assertEq(page.errors.length, 0, 'no page errors: ' + page.errors.join('; '));
  await page.close();
};
