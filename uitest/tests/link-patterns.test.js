// Settings → link patterns: the example previews the link before saving;
// once saved, matching text in a document renders as that link, while the
// markdown file stays as it is
const { assert, assertEq } = require('../helpers');

module.exports = async ctx => {
  const base = `http://127.0.0.1:${new URL(ctx.url('x.md')).port}`;
  const settings = await ctx.browser.newPage({ viewportSize: { width: 1000, height: 800 } });
  settings.errors = [];
  settings.on('pageerror', e => settings.errors.push(String(e.message)));
  await settings.goto(`${base}/?t=${ctx.token}&settings=1`, { waitUntil: 'networkidle' });
  await settings.click('.sadd');
  const fill = async (key, v) => settings.fill(`.srule input[data-key="${key}"]`, v);
  await fill('pattern', String.raw`\bZZT-(\d+)\b`);
  await fill('url', 'acme.atlassian.net/browse/ZZT-$1');
  await fill('example', 'Fixed in ZZT-1203, see `ZZT-9` in code.');
  const pv = await settings.evaluate(() => ({
    links: [...document.querySelectorAll('.srendered a')].map(a => [a.textContent, a.getAttribute('href')]),
    listed: [...document.querySelectorAll('.smatches li')].map(li => li.textContent),
    state: document.querySelector('.sstate').textContent,
  }));
  assertEq(JSON.stringify(pv.links), JSON.stringify([['ZZT-1203', 'https://acme.atlassian.net/browse/ZZT-1203']]),
    'the example renders its link (code left alone)');
  assert(pv.listed.some(t => t.includes('https://acme.atlassian.net/browse/ZZT-1203')), 'the link is spelled out: ' + pv.listed);
  assertEq(pv.state, 'Unsaved changes', 'nothing saved yet');

  // a bad pattern says so instead of previewing
  await fill('pattern', '(');
  const err = await settings.textContent('.serr');
  assert(/not a valid regular expression/.test(err), 'invalid pattern reported: ' + err);
  await fill('pattern', String.raw`\bZZT-(\d+)\b`);

  await settings.click('.ssave');
  await settings.waitForFunction(() => document.querySelector('.sstate').textContent === 'Saved');
  assertEq(settings.errors.length, 0, 'no page errors: ' + settings.errors.join('; '));

  const src = [
    '# Links',
    '',
    'The ticket ZZT-77 is open; `ZZT-78` is code, [ZZT-79](https://example.com) a link.',
    '',
    '- [ ] Alice (2026-09-01 10:00:00): **About ZZT-80** <!--thread-->',
    '  see ZZT-81',
    '',
  ].join('\n');
  const doc = ctx.fixture('link-patterns.md', src);
  const page = await ctx.open(doc);
  const r = await page.evaluate(() => ({
    links: [...document.querySelectorAll('a.plink')].map(a => [a.textContent.trim(), a.getAttribute('href')]),
    code: document.querySelector('#doc code').textContent,
    other: document.querySelector('#doc a[href="https://example.com"]').textContent.trim(),
  }));
  const got = Object.fromEntries(r.links);
  assertEq(got['ZZT-77'], 'https://acme.atlassian.net/browse/ZZT-77', 'prose match is a link');
  assertEq(got['ZZT-81'], 'https://acme.atlassian.net/browse/ZZT-81', 'comment match is a link');
  assert(!('ZZT-78' in got) && r.code === 'ZZT-78', 'code stays code');
  assert(!('ZZT-79' in got) && r.other === 'ZZT-79', 'an existing link keeps its own target');
  assertEq(ctx.read(doc), src, 'the markdown file is unchanged');

  // a change in Settings reaches the open document without a reload
  await settings.fill('.srule input[data-key="url"]', 'other.example/$0');
  await settings.click('.ssave');
  await page.waitForFunction(() => {
    const a = [...document.querySelectorAll('a.plink')].find(x => x.textContent.trim() === 'ZZT-77');
    return a && a.getAttribute('href') === 'https://other.example/ZZT-77';
  }, { timeout: 10000 });

  // the suite shares one prefs file: leave no patterns behind
  await fetch(`${base}/api/prefs?t=${ctx.token}`, { method: 'POST', body: JSON.stringify({ linkRules: null }) });
  await settings.close();
  await page.close();
};
