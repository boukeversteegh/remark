// the sidebar resizes by dragging its right edge, and the width persists
const { assert } = require('../helpers');

module.exports = async ctx => {
  const doc = ctx.fixture('sidebar.md', [
    '# Sidebar',
    '',
    '- [ ] Me (2026-09-01 10:00:00): **A thread with a fairly long title that a narrow sidebar cuts off** <!--thread-->',
    '  body',
    '',
  ].join('\n'));
  const page = await ctx.open(doc);
  await page.waitForSelector('#outlineDrag', { timeout: 4000 });
  await page.evaluate(() => setZoom(1)); // another test may have left a zoom behind
  await page.waitForTimeout(300);
  const before = await page.evaluate(() =>
    Math.round(document.getElementById('outline').getBoundingClientRect().width));
  await page.evaluate(() => {
    const h = document.getElementById('outlineDrag');
    h.dispatchEvent(new PointerEvent('pointerdown', { pointerId: 1, clientX: 268, bubbles: true }));
    h.dispatchEvent(new PointerEvent('pointermove', { pointerId: 1, clientX: 400, bubbles: true }));
    h.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1, clientX: 400, bubbles: true }));
  });
  await page.waitForTimeout(600);
  const after = await page.evaluate(() =>
    Math.round(document.getElementById('outline').getBoundingClientRect().width));
  assert(after > before + 100, `dragging widens the sidebar (${before} -> ${after})`);
  const saved = await (await fetch(`http://127.0.0.1:7461/api/prefs?t=${ctx.token}`)).json();
  assert(saved.outlineW >= 380 && saved.outlineW <= 420, 'the width persists, got ' + saved.outlineW);

  // a cut-off title shows whole on hover, as an overlay that moves nothing
  await page.evaluate(() => { document.documentElement.style.setProperty('--outlinew', '200px'); });
  await page.waitForTimeout(200);
  const row = await page.$('#outline .otrow');
  const box = await row.boundingBox();
  await row.hover();
  const peek = await page.$eval('#outline .opeek', el => {
    const t = el.querySelector('.otxt');
    return { w: el.getBoundingClientRect().width, cut: t.scrollWidth > t.clientWidth + 1 };
  });
  assert(peek.w > box.width + 50, `the overlay reaches past the sidebar (${box.width} -> ${peek.w})`);
  assert(!peek.cut, 'the overlay shows the whole title');
  const box2 = await row.boundingBox();
  assert(box2.width === box.width && box2.y === box.y, 'the row itself does not move');
  await page.mouse.move(900, 700);
  assert((await page.$$('#outline .opeek')).length === 0, 'leaving the row removes the overlay');

  // double-clicking the grip fits the longest title
  await page.dblclick('#outlineDrag');
  await page.waitForTimeout(300);
  const fit = await page.$eval('#outline .otrow .otxt', t => t.scrollWidth <= t.clientWidth + 1);
  assert(fit, 'double-click sizes the sidebar to the longest title');
  await page.close();

  // a window opened at phone width and widened later still gets the grip,
  // and a real mouse drag on it resizes the sidebar
  const narrow = await ctx.browser.newPage({ viewportSize: { width: 600, height: 800 } });
  await narrow.goto(ctx.url(doc), { waitUntil: 'networkidle' });
  await narrow.waitForTimeout(500);
  await narrow.setViewportSize({ width: 1100, height: 800 });
  await narrow.waitForTimeout(500);
  await narrow.evaluate(() => { document.documentElement.style.setProperty('--outlinew', '268px'); setZoom(1); });
  await narrow.waitForTimeout(300);
  const grip = await narrow.$('#outlineDrag');
  assert(grip, 'the grip exists after widening from the phone layout');
  const gb = await grip.boundingBox();
  assert(gb && gb.height > 100, 'the grip is visible after widening');
  const w0 = await narrow.evaluate(() => document.getElementById('outline').getBoundingClientRect().width);
  await narrow.mouse.move(gb.x + gb.width / 2, gb.y + gb.height / 2);
  await narrow.mouse.down();
  await narrow.mouse.move(gb.x + 150, gb.y + gb.height / 2, { steps: 8 });
  await narrow.mouse.up();
  await narrow.waitForTimeout(300);
  const w1 = await narrow.evaluate(() => document.getElementById('outline').getBoundingClientRect().width);
  assert(w1 > w0 + 100, `a real mouse drag widens the sidebar (${w0} -> ${w1})`);
  await narrow.close();
};
