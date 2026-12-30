// A narrow web window keeps the header controls visible and tappable,
// including Back and a busy plugin page. Check both the fitted header
// and the CSS fallback when the fitting script cannot load.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { loopNoticeCounts } = require("./page-loops.cjs");

const assets = process.env.MAGPIE_ASSETS ? path.resolve(process.env.MAGPIE_ASSETS) : path.resolve(__dirname, "../assets");
const LANGS = (process.env.LANGS || "en,zh,zh-TW,ja,de,ko").split(",");
const WIDTHS = [320, 360, 390, 430, 768];

function serve(lang, ctl) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:${JSON.stringify(lang)},theme:"${ctl.theme || "light"}",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/phonetop.js" && ctl.without) return route.fulfill({ status: 404, body: "" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: ctl.theme || "light", redact: true } });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/settings") return json({ lang, theme: ctl.theme || "light", web: true });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

async function open(browser, lang, ctl) {
  const context = await browser.newContext({ viewport: { width: 390, height: 780 }, deviceScaleFactor: 2, hasTouch: true, isMobile: browser.browserType().name() === "chromium", reducedMotion: "reduce" });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  page.errors = [];
  // a phone's header fits itself without WebKit's observer loop; above 760px
  // it is app.js' fitTop
  loopNoticeCounts(page);
  page.on("pageerror", (e) => { if (page.viewportSize().width < 761 || !/^ResizeObserver loop/.test(e.message)) page.errors.push(e.message); });
  await page.route("**/*", serve(lang, ctl));
  await page.goto("http://magpie.test/");
  await page.locator("#prefs").waitFor();
  if (!ctl.without) await page.evaluate(async () => { await import("/phonetop.js"); });
  await page.evaluate(() => import("/pagebusy.js"));
  return page;
}

// what else stands in the header: Back, and a plugin's page at work, whose
// pill keeps its room until it has faded out
const beside = async (page, on) => {
  await page.evaluate((on) => {
    backTo = on ? { view: "settings" } : null;
    renderBack();
    pageBusy(new Map(on ? [["x", { busy: true, shown: false, frame: document.body, entry: {} }]] : []), () => "Weather in Donaudampfschifffahrt");
  }, on);
  await page.locator("#pageBusy").waitFor({ state: on ? "visible" : "hidden" });
};

// every control of the header, with what is wrong with where it stands
// (width: innerWidth grows with what is past the edge on a phone's Chromium)
const faults = (page, width) => page.evaluate((width) => {
  const out = [], seen = (e) => { const r = e.getBoundingClientRect(); return r.width > 0 && r.height > 0 && getComputedStyle(e).visibility !== "hidden"; };
  const all = [...document.querySelectorAll(".top button, .top .brand")].filter((e) => !e.closest("#nav") && seen(e));
  const box = new Map(all.map((e) => [e, e.getBoundingClientRect()])), name = (e) => e.id || e.className;
  for (const [e, r] of box) {
    if (r.left < -0.5 || r.right > width + 0.5) out.push(`${name(e)} is past the window's edge: ${r.left.toFixed(1)} to ${r.right.toFixed(1)} of ${width}`);
    for (const [o, q] of box) if (o !== e && r.left < q.right - 0.5 && q.left < r.right - 0.5 && r.top < q.bottom - 0.5 && q.top < r.bottom - 0.5) out.push(`${name(e)} is over ${name(o)}`);
    if (e.matches("button") && getComputedStyle(e).pointerEvents !== "none") {
      const at = document.elementFromPoint((r.left + r.right) / 2, (r.top + r.bottom) / 2);
      if (!at || !e.contains(at)) out.push(`${name(e)} doesn't take its tap: ${at ? name(at) || at.tagName : "nothing"}`);
    }
  }
  if (!box.has(document.querySelector("#prefs")) && !document.body.classList.contains("side-nav")) out.push("Settings isn't there");
  if (document.documentElement.scrollWidth > width) out.push("the page scrolls sideways");
  return [...new Set(out)];
}, width);

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the web header keeps its buttons in the window", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of LANGS) {
      for (const [theme, without] of [["light", false], ["dark", false], ["light", true]]) {
        await t.test(`${lang}, ${theme}${without ? ", CSS fallback" : ""}`, async (t) => {
          const page = await open(browser, lang, { theme, without });
          t.after(() => page.context().close());
          assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), theme);
          for (const width of WIDTHS) {
            await page.setViewportSize({ width, height: 780 });
            for (const more of [false, true]) {
              await beside(page, more);
              await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
              assert.deepEqual(await faults(page, width), [], `${width}px${more ? ", with Back and a page at work" : ""}`);
            }
          }
          assert.deepEqual(page.errors, []);
        });
      }
    }
  });
}
