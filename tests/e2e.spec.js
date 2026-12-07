// Browser integration tests for Starfall.
//
// These tests boot the real wasm build through the local Go server and drive
// it the way a player would: keyboard input, rendered pixels, and the
// window.__starfall read-only test bridge exposed by cmd/web/main.go.
//
// The bridge never mutates simulation state, so it cannot affect the
// deterministic core covered by the Go unit tests.
const { test, expect } = require('@playwright/test');

// Collects page errors and console errors so every test can assert a clean run.
function trackErrors(page) {
  const errors = [];
  page.on('pageerror', (e) => errors.push('pageerror: ' + e.message));
  page.on('console', (m) => {
    if (m.type() === 'error') errors.push('console.error: ' + m.text());
  });
  return errors;
}

// Waits until the wasm instance has started: the boot overlay is removed and
// the test bridge is present.
async function waitBooted(page) {
  await expect(page.locator('#boot')).toHaveCount(0, { timeout: 30_000 });
  await page.waitForFunction(() => window.__starfall && window.__starfall.ready());
}

test('page head carries a game-first title, inline favicon, and share metadata', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');

  // Plain DOM reads — no wasm boot needed for this one.
  const head = await page.evaluate(() => {
    const content = (sel) => document.querySelector(sel)?.getAttribute('content') ?? null;
    const icon = document.querySelector('link[rel~="icon"]');
    return {
      title: document.title,
      description: content('meta[name="description"]'),
      themeColor: content('meta[name="theme-color"]'),
      iconHref: icon?.getAttribute('href') ?? null,
      iconType: icon?.getAttribute('type') ?? null,
      ogType: content('meta[property="og:type"]'),
      ogSiteName: content('meta[property="og:site_name"]'),
      ogTitle: content('meta[property="og:title"]'),
      ogDescription: content('meta[property="og:description"]'),
      ogUrl: content('meta[property="og:url"]'),
    };
  });

  // The tab/SERP title must lead with the game name, not the tech stack.
  expect(head.title.startsWith('Starfall')).toBe(true);
  expect(head.description, 'meta description present').toBeTruthy();
  expect(head.description.length, 'a real description, not a stub').toBeGreaterThan(40);
  expect(head.themeColor, 'theme color matches the page background').toBe('#05060d');

  // Favicon: inline SVG data URI, keeping the project free of asset files.
  expect(head.iconType, 'favicon declared as SVG').toBe('image/svg+xml');
  expect(head.iconHref, 'favicon is an inline data URI').toMatch(/^data:image\/svg\+xml,/);

  // Open Graph tags power link previews when the URL gets shared.
  expect(head.ogType).toBe('website');
  expect(head.ogSiteName).toBe('Starfall');
  expect(head.ogTitle).toContain('Starfall');
  expect(head.ogDescription, 'OG description mirrors the meta description').toBe(head.description);
  expect(head.ogUrl).toBe('https://andrewbenton.github.io/starfall/');

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('boots the wasm game and keeps the render loop running', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Menu');

  // The requestAnimationFrame loop must keep advancing frames.
  const f1 = await page.evaluate(() => window.__starfall.frame());
  await page.waitForTimeout(600);
  const f2 = await page.evaluate(() => window.__starfall.frame());
  expect(f2, 'render loop should advance frames').toBeGreaterThan(f1);

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('renders graphics to the WebGL canvas', async ({ page }) => {
  const errors = trackErrors(page);
  // ?preserve=1 makes the renderer keep the drawing buffer so we can sample it.
  await page.goto('/?preserve=1');
  await waitBooted(page);
  await page.waitForFunction(() => window.__starfall.frame() > 5);

  const stats = await page.evaluate(() => {
    const c = document.getElementById('gl');
    const gl = c.getContext('webgl');
    if (!gl) return { error: 'no webgl context on #gl' };
    const w = c.width;
    const h = c.height;
    const px = new Uint8Array(w * h * 4);
    gl.readPixels(0, 0, w, h, gl.RGBA, gl.UNSIGNED_BYTE, px);
    const seen = new Set();
    let nonBg = 0;
    for (let i = 0; i < px.length; i += 4) {
      const r = px[i];
      const g = px[i + 1];
      const b = px[i + 2];
      seen.add((r << 16) | (g << 8) | b);
      // The clear color is ~(3,4,13); anything else is drawn content (stars).
      if (Math.abs(r - 3) > 12 || Math.abs(g - 4) > 12 || Math.abs(b - 13) > 12) {
        nonBg++;
      }
    }
    return { w, h, distinct: seen.size, nonBg };
  });

  if (stats.error) throw new Error(stats.error);
  expect(stats.distinct, 'expected multiple colors on the canvas').toBeGreaterThan(1);
  expect(stats.nonBg, 'expected drawn (non-background) pixels').toBeGreaterThan(50);

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('starts a two-player match from the keyboard', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await page.keyboard.press('3'); // menu: two-player

  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()), { timeout: 10_000 })
    .toBe('Playing');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.mode()))
    .toBe('two-player');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.enemyCount()), { timeout: 10_000 })
    .toBeGreaterThan(0);

  // The stage identity tracks the wave cycle: stage = ceil(wave / 5), so
  // the first match always opens in stage 1.
  const { wave, stage } = await page.evaluate(() => ({
    wave: window.__starfall.wave(),
    stage: window.__starfall.stage(),
  }));
  expect(stage, 'stage should be ceil(wave / StageWaves)').toBe(Math.ceil(wave / 5));
  expect(stage, 'a fresh match opens in stage 1').toBe(1);

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('starts a solo match with no CPU opponent', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await page.keyboard.press('2'); // menu: solo — straight into the match

  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()), { timeout: 10_000 })
    .toBe('Playing');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.mode()))
    .toBe('solo');

  // Exactly one ship, and it is the human: no CPU rival anywhere.
  const ships = await page.evaluate(() => window.__starfall.ships());
  expect(ships.length).toBe(1);
  expect(ships[0].isCPU, 'solo has no CPU opponent').toBe(false);

  // The swarm still spawns and firing keeps everything healthy.
  await expect
    .poll(() => page.evaluate(() => window.__starfall.enemyCount()), { timeout: 10_000 })
    .toBeGreaterThan(0);
  await page.keyboard.down('Space');
  await page.waitForTimeout(1200);
  await page.keyboard.up('Space');

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('powerups start clean and firing keeps the page healthy', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await page.keyboard.press('3');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');

  // A fresh match has no drops in flight and no weapon levels stacked.
  expect(await page.evaluate(() => window.__starfall.powerupCount())).toBe(0);
  const ships = await page.evaluate(() => window.__starfall.ships());
  expect(ships.length).toBe(2);
  for (const s of ships) {
    expect(s.multi, 'fresh ships carry no multi-shot').toBe(0);
    expect(s.spread, 'fresh ships carry no spread shot').toBe(0);
    expect(s.missile, 'fresh ships carry no homing missiles').toBe(0);
    expect(s.speed, 'fresh ships carry no speed boost').toBe(0);
  }

  // Fire both ships for a few seconds. Drops may or may not appear (they
  // are chance-based), but the sim, renderer, and bridge must all stay
  // healthy while they fall.
  await page.keyboard.down('Space');
  await page.keyboard.down('Enter');
  await page.waitForTimeout(2500);
  await page.keyboard.up('Space');
  await page.keyboard.up('Enter');

  await expect
    .poll(() => page.evaluate(() => window.__starfall.frame()))
    .toBeGreaterThan(0);
  expect(await page.evaluate(() => typeof window.__starfall.powerupCount())).toBe('number');
  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('keyboard input moves a ship and advances the simulation', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await page.keyboard.press('3');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');

  const before = await page.evaluate(() => window.__starfall.ships()[0]);
  const ck1 = await page.evaluate(() => window.__starfall.checksum());

  // Hold P1 "right" (D) briefly.
  await page.keyboard.down('d');
  await page.waitForTimeout(400);
  await page.keyboard.up('d');

  const after = await page.evaluate(() => window.__starfall.ships()[0]);
  const ck2 = await page.evaluate(() => window.__starfall.checksum());

  expect(after.x, 'ship should move right while D is held').toBeGreaterThan(before.x + 20);
  expect(ck2, 'simulation checksum should change as time advances').not.toBe(ck1);

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('pause toggles the game state', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await page.keyboard.press('3');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');

  await page.keyboard.press('p');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Paused');

  await page.keyboard.press('p');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('modifier-key chords are left to the browser', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  // Synthetic cancelable events expose exactly what the key handler does to
  // each event: bare game keys are still swallowed so the page never scrolls
  // mid-fight, while Ctrl/Cmd/Alt chords pass through untouched so shortcuts
  // like reload, print, and save keep working. Each keydown gets a matching
  // keyup so no held-key state leaks between the checks.
  const prevented = await page.evaluate(() => {
    const fire = (init) => {
      const opts = { bubbles: true, cancelable: true, ...init };
      const downEv = new KeyboardEvent('keydown', opts);
      document.dispatchEvent(downEv);
      document.dispatchEvent(new KeyboardEvent('keyup', opts));
      return downEv.defaultPrevented;
    };
    return {
      bareGameKey: fire({ code: 'Space' }),
      nonGameKey: fire({ code: 'KeyQ' }),
      ctrlChord: fire({ code: 'Space', ctrlKey: true }),
      metaChord: fire({ code: 'Space', metaKey: true }),
      altChord: fire({ code: 'Space', altKey: true }),
      shiftChord: fire({ code: 'Space', shiftKey: true }),
    };
  });
  expect(prevented.bareGameKey, 'bare game keys should be preventDefault-ed').toBe(true);
  expect(prevented.nonGameKey, 'non-game keys were never intercepted').toBe(false);
  expect(prevented.ctrlChord, 'Ctrl chords must keep their browser default').toBe(false);
  expect(prevented.metaChord, 'Cmd chords must keep their browser default').toBe(false);
  expect(prevented.altChord, 'Alt chords must keep their browser default').toBe(false);
  // Shift is deliberately not treated as a browser modifier: combos stay
  // game input, so they must still be swallowed like bare keys.
  expect(prevented.shiftChord, 'Shift combos remain game input').toBe(true);

  // Chords must not drive the game either: Ctrl+2 at the menu does not start
  // a match, and Ctrl+Escape mid-match does not pause it.
  await page.keyboard.press('Control+2');
  expect(await page.evaluate(() => window.__starfall.state()), 'chord must not select').toBe('Menu');
  await page.keyboard.press('2');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');
  await page.keyboard.press('Control+Escape');
  expect(await page.evaluate(() => window.__starfall.state()), 'chord must not pause').toBe('Playing');

  // A movement key released while a modifier is held must not stay latched:
  // the browser reports that keyup with the modifier flag set, and ignoring
  // it would leave the ship drifting until the window loses focus.
  const y0 = (await page.evaluate(() => window.__starfall.ships()[0])).y;
  await page.keyboard.down('w');
  await page.waitForTimeout(400);
  const y1 = (await page.evaluate(() => window.__starfall.ships()[0])).y;
  expect(Math.abs(y1 - y0), 'holding W should move the ship').toBeGreaterThan(20);
  await page.keyboard.down('Control');
  await page.keyboard.up('w'); // this keyup arrives flagged with ctrlKey
  await page.keyboard.up('Control');
  await page.waitForTimeout(400);
  const y2 = (await page.evaluate(() => window.__starfall.ships()[0])).y;
  expect(Math.abs(y2 - y1), 'releasing W under Ctrl must not leave it latched').toBeLessThan(20);

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('pause menu offers options and quit-to-menu', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await page.keyboard.press('3'); // two-player
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');

  await page.keyboard.press('p');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Paused');

  // Pause menu row 2: open the options screen mid-match and adjust the
  // frame-rate cap (row 0, OFF -> 30).
  await page.keyboard.press('2');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Options');
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.maxFPS()))
    .toBe(30);

  // Back returns to the pause menu, keeping the match on hold.
  await page.keyboard.press('Escape');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Paused');
  expect(await page.evaluate(() => window.__starfall.maxFPS())).toBe(30);

  // Row 1: resume from the pause menu.
  await page.keyboard.press('p');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');

  // Row 3: quit to the main menu.
  await page.keyboard.press('p');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Paused');
  await page.keyboard.press('3');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Menu');

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('bullets carry each pilot identity color', async ({ page }) => {
  const errors = trackErrors(page);
  // ?preserve=1 keeps the drawing buffer so we can sample rendered pixels.
  await page.goto('/?preserve=1');
  await waitBooted(page);

  await page.keyboard.press('3'); // two-player: both human identities active
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');

  // Both players hold fire: P1's shots are pale cyan, P2's pale amber.
  await page.keyboard.down('Space');
  await page.keyboard.down('Enter');

  // Sample the framebuffer until both bullet colors show up. The windows are
  // tuned so stars, engine flames, and enemy fire cannot match them.
  const result = await page.evaluate(() => new Promise((resolve) => {
    const c = document.getElementById('gl');
    const gl = c.getContext('webgl');
    if (!gl) { resolve({ error: 'no webgl context on #gl' }); return; }
    const w = c.width;
    const h = c.height;
    const px = new Uint8Array(w * h * 4);
    // Bullet = ship hue whitened by 45% (internal/render/palette.go).
    const targets = [
      { name: 'P1 cyan bullets', rgb: [164, 241, 255] },
      { name: 'P2 amber bullets', rgb: [255, 206, 150] },
    ];
    const tol = 40;   // per-channel slack for blending and antialiasing
    const minPx = 4;  // require a real cluster, not a stray edge pixel
    const found = {};
    let frames = 0;
    const tick = () => {
      frames++;
      if (frames % 8 === 1) {
        gl.readPixels(0, 0, w, h, gl.RGBA, gl.UNSIGNED_BYTE, px);
        for (const t of targets) {
          if (found[t.name]) continue;
          let n = 0;
          for (let i = 0; i < px.length; i += 4) {
            if (Math.abs(px[i] - t.rgb[0]) <= tol &&
                Math.abs(px[i + 1] - t.rgb[1]) <= tol &&
                Math.abs(px[i + 2] - t.rgb[2]) <= tol &&
                ++n >= minPx) {
              found[t.name] = true;
              break;
            }
          }
        }
      }
      const done = (found['P1 cyan bullets'] && found['P2 amber bullets']) ||
        frames > 150;
      if (done) resolve({ found, frames });
      else requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  }));

  await page.keyboard.up('Space');
  await page.keyboard.up('Enter');

  if (result.error) throw new Error(result.error);
  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('options menu adjusts settings and they persist into a match', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  await page.keyboard.press('4'); // menu: options
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Options');

  // Row 0 is the frame-rate cap: step it OFF -> 30.
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.maxFPS()))
    .toBe(30);

  // Down to the FPS counter row and turn it on.
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.showFPS()))
    .toBe(true);

  // Down to the colorblind row and turn it on.
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.colorblind()))
    .toBe(true);

  // Down through the two volume rows and step them FULL -> OFF.
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.musicVol()))
    .toBe(0);
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.sfxVol()))
    .toBe(0);

  // Back to the menu: settings stick (localStorage) and a match still starts.
  await page.keyboard.press('Escape');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Menu');

  await page.keyboard.press('3');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()))
    .toBe('Playing');
  const opts = await page.evaluate(() => ({
    maxFPS: window.__starfall.maxFPS(),
    showFPS: window.__starfall.showFPS(),
    colorblind: window.__starfall.colorblind(),
    musicVol: window.__starfall.musicVol(),
    sfxVol: window.__starfall.sfxVol(),
  }));
  expect(opts).toEqual({
    maxFPS: 30,
    showFPS: true,
    colorblind: true,
    musicVol: 0,
    sfxVol: 0,
  });

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('audio engine starts on a user gesture', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  // Browsers only allow audio after a gesture; any keypress resumes the
  // AudioContext, and the bridge reports its live state.
  await page.keyboard.press('Enter');
  await expect
    .poll(
      () => page.evaluate(() => window.__starfall.audioState()),
      { timeout: 5000 },
    )
    .toBe('running');

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test('frame-rate cap paces rendered frames to the chosen limit', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  // Options: step the frame-rate cap OFF -> 30 and leave.
  await page.keyboard.press('4');
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => page.evaluate(() => window.__starfall.maxFPS()))
    .toBe(30);
  await page.keyboard.press('Escape');

  // Count rendered frames over a window; the cap should hold the rate
  // near 30 regardless of the display's refresh rate. (Before the
  // tolerance fix, caps at the refresh rate under-ran badly; this guards
  // the pacing math generally.)
  const f0 = await page.evaluate(() => window.__starfall.frame());
  await page.waitForTimeout(1500);
  const f1 = await page.evaluate(() => window.__starfall.frame());
  const fps = (f1 - f0) / 1.5;
  expect(fps, `expected ~30 rendered frames/s, got ${fps.toFixed(1)}`).toBeGreaterThan(25);
  expect(fps, `expected ~30 rendered frames/s, got ${fps.toFixed(1)}`).toBeLessThan(36);

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

// --- Keyboard-required notice (no touch controls exist yet) -----------------

test('desktop play is untouched by the keyboard notice', async ({ page }) => {
  const errors = trackErrors(page);
  await page.goto('/');
  await waitBooted(page);

  // Default desktop context: fine pointer, wide viewport — the notice must
  // stay out of the way, including once gameplay starts.
  const notice = page.locator('#keyboard-notice');
  await expect(notice).toBeHidden();

  await page.keyboard.press('2'); // menu: solo
  await expect
    .poll(() => page.evaluate(() => window.__starfall.state()), { timeout: 10_000 })
    .toBe('Playing');
  await expect(notice).toBeHidden();

  expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
});

test.describe('touch devices', () => {
  // Phone-like context: Chromium reports a coarse primary pointer whenever
  // hasTouch emulation is on, which is what real phones do.
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test('phones get a keyboard-required notice and can dismiss it', async ({ page }) => {
    const errors = trackErrors(page);
    await page.goto('/');
    await waitBooted(page); // the wasm boots fine behind the notice

    const notice = page.locator('#keyboard-notice');
    await expect(notice).toBeVisible();
    await expect(notice).toContainText('Keyboard required');
    await expect(notice).toContainText('number keys for the menus');

    // Tapping clears it — tablets with Bluetooth keyboards can genuinely play.
    await notice.tap();
    await expect(notice).toBeHidden();

    // ...and the dismissed notice leaves a fully playable game behind.
    await page.keyboard.press('2'); // menu: solo
    await expect
      .poll(() => page.evaluate(() => window.__starfall.state()), { timeout: 10_000 })
      .toBe('Playing');

    expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
  });
});

test.describe('narrow viewports', () => {
  // No touch emulation: reports a fine pointer, so only the phone-sized
  // viewport heuristic can trigger here (mirrors a phone browser in
  // "desktop mode", or a deliberately tiny desktop window).
  test.use({ viewport: { width: 500, height: 900 } });

  test('phone-sized windows get the notice without any touch support', async ({ page }) => {
    const errors = trackErrors(page);
    await page.goto('/');
    await waitBooted(page);

    const notice = page.locator('#keyboard-notice');
    await expect(notice).toBeVisible();
    expect(
      await page.evaluate(() => window.matchMedia('(pointer: coarse)').matches),
      'this scenario must exercise the viewport branch, not the pointer branch',
    ).toBe(false);

    await notice.click();
    await expect(notice).toBeHidden();

    expect(errors, 'unexpected page errors: ' + errors.join(' | ')).toEqual([]);
  });
});