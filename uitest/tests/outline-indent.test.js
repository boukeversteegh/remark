// a thread row steps in with its section: under a subsection it sits in
// that subsection's title column, not its parent's
const { assertEq } = require('../helpers');

module.exports = async ctx => {
  const doc = ctx.fixture('outline-indent.md', [
    '# Indent',
    '',
    '## Two',
    '',
    'Text.',
    '',
    '- [ ] Me (2026-09-01 10:00:00): **T2** <!--thread-->',
    '  in the level-2 section',
    '',
    '### Three',
    '',
    'Text.',
    '',
    '- [ ] Me (2026-09-01 10:01:00): **T3** <!--thread-->',
    '  in the level-3 section',
    '',
    '#### Four',
    '',
    'Text.',
    '',
    '- [ ] Me (2026-09-01 10:02:00): **T4** <!--thread-->',
    '  in the level-4 section',
    '',
  ].join('\n'));
  const page = await ctx.open(doc);
  const r = await page.evaluate(() => {
    const nav = document.getElementById('outline');
    const left = el => Math.round(el.getBoundingClientRect().left);
    const title = t => left([...nav.querySelectorAll('.orow .otitle')].find(x => x.textContent === t));
    const dot = t => left([...nav.querySelectorAll('.otrow')].find(x => x.querySelector('.otxt').textContent === t).querySelector('.ostat'));
    return {
      d2: dot('T2') - title('Two'),
      d3: dot('T3') - title('Three'),
      d4: dot('T4') - title('Four'),
    };
  });
  assertEq(r.d2, 0, 'level-2 thread dot sits in its title column');
  assertEq(r.d3, 0, 'level-3 thread dot sits in its title column');
  assertEq(r.d4, 0, 'level-4 thread dot sits in its title column');
  await page.close();
};
