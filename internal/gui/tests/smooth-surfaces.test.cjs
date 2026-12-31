// Check first-party component geometry without an app process or gateway.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { PNG } = require("playwright-core/lib/utilsBundle");

const assets = path.resolve(process.env.MAGPIE_ASSETS || path.join(__dirname, "../assets"));
const engines = { chromium, webkit };
for (const engine of (process.env.MAGPIE_CORNERS_ENGINE || "chromium,webkit").split(",")) {
  test(`${engine}: controls, cards, and capsules have distinct corners`, async (t) => {
    const browser = await engines[engine].launch();
    t.after(() => browser.close());
    const page = await browser.newPage({ viewport: { width: 640, height: 520 }, reducedMotion: "reduce" });
    await page.setDefaultTimeout(60000);
    await page.setDefaultNavigationTimeout(60000);
    await page.setContent(`<!doctype html><html data-theme="light"><body>
      <div id="list" class="list"></div><div id="round" class="list"></div>
      <div id="card" class="subscription-card"></div><div id="panel" class="pq-card"></div>
      <div id="routing" class="rt">
        <div class="rt-stage">
          <div id="source" class="rt-node rt-src">Agent</div>
          <div id="hub" class="rt-node rt-hub">magpie</div>
          <ul class="rt-accts"><li id="destination" class="on">Model</li></ul>
        </div>
      </div>
      <div id="pop" class="pop"></div><div class="modal"><div id="dialog" class="dialog"></div></div>
      <div id="library" class="lib-hubnode"></div><div id="sessions" class="sm-slot-resume"></div>
      <div id="plugins" class="pm-hero"></div><div id="masking" class="msk-card"></div>
      <div id="context" class="ctx-health"></div><div id="square"></div>
      <div class="seg"><button id="badged" class="has-dot">A</button></div>
      <div id="ring" class="page-busy-spin"></div>
      <button id="pill" class="rt-day on">Live</button>
      <button id="switch-on" class="lib-switch ag-conn on" role="switch" aria-checked="true"><i></i></button>
      <button id="switch-off" class="lib-switch ag-conn" role="switch" aria-checked="false"><i></i></button>`);
    for (const file of ["app.css", "plugins.css", "context.css", "plugins/routing/routing.css",
      "plugins/library/shared.css", "plugins/library/library.css", "plugins/sessions/sessions.css", "plugins/redact/redact.css"]) {
      await page.addStyleTag({ content: await fs.readFile(path.join(assets, file), "utf8") });
    }
    const [control, surface, round] = await page.evaluate(() => {
      const probe = document.createElement("div");
      document.body.append(probe);
      return ["superellipse(1.25)", "superellipse(1.5)", "round"].map((shape) => {
        probe.style.setProperty("corner-shape", shape);
        return getComputedStyle(probe).getPropertyValue("corner-shape");
      });
    });
    const style = (selector, pseudo) => page.locator(selector).evaluate((el, part) => {
      const css = getComputedStyle(el, part);
      return [css.borderTopLeftRadius, css.getPropertyValue("corner-shape")];
    }, pseudo);
    for (const [id, radius] of Object.entries({ list: "12px", card: "10px", panel: "11px", routing: "16px",
      pop: "11px", dialog: "14px", library: "11px", plugins: "14px", masking: "14px" })) {
      assert.deepEqual(await style(`#${id}`), [radius, surface], id);
    }
    for (const id of ["source", "hub", "destination"]) {
      assert.deepEqual(await style(`#${id}`), ["12px", control], id);
    }
    const routing = await page.evaluate(() => {
      const css = (id) => getComputedStyle(document.getElementById(id));
      return [css("hub").boxShadow, css("hub").borderTopColor, css("destination").borderTopColor, css("source").borderTopColor];
    });
    assert.equal(routing[0], "none", "the hub does not stack a second outline around its border");
    assert.equal(routing[1], routing[2], "the active nodes have the same stroke");
    assert.notEqual(routing[1], routing[3], "the active nodes are still distinct from the source");
    assert.deepEqual(await style("#sessions"), ["7px", control]);
    assert.deepEqual(await style("#context"), ["9px", round]);
    assert.deepEqual(await style("#pill"), ["999px", round]);
    for (const state of ["on", "off"]) {
      assert.deepEqual(await style(`#switch-${state}`), ["999px", round], `${state} switch is a capsule`);
      assert.deepEqual(await style(`#switch-${state} i`), ["50%", round], `${state} thumb stays round`);
    }
    assert.deepEqual(await style("#ring"), ["50%", round]);
    assert.deepEqual(await style("#badged", "::after"), ["50%", round]);
    assert.equal((await style("#square"))[0], "0px");
    if (surface === round) return;

    // Paint a swatch rather than keeping a full-screen screenshot golden.
    await page.addStyleTag({ content: `
      html body { display: flex; gap: 12px; padding: 16px; background: #000; }
      body > :not(#list, #round, #switch-on) { display: none; }
      #list, #round { width: 72px; height: 56px; border: 0; background: #fff; }
      #round { corner-shape: round; }
      #switch-on { background: #fff; }
      #switch-on i { visibility: hidden; }
    ` });
    async function paint(id, width, height) {
      const image = PNG.sync.read(await page.locator(`#${id}`).screenshot({ scale: "css" }));
      assert.deepEqual([image.width, image.height], [width, height]);
      return (x, y) => image.data[(y * width + x) * 4];
    }
    const smooth = await paint("list", 72, 56);
    const arc = await paint("round", 72, 56);
    const capsule = await paint("switch-on", 32, 19);
    assert.ok(smooth(0, 0) < 30, "the surface still has a rounded tip");
    assert.ok(smooth(4, 2) > arc(4, 2) + 20, "the surface paints a fuller shoulder than a circular arc");
    assert.ok(capsule(1, 2) < 30 && capsule(1, 9) > 225, "the switch ends are curved, not squared off");
  });
}
