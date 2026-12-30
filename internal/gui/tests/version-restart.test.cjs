// Run with Node's test runner and Playwright on the module path; see README.md.
// Settings › About shows the local version and restarts without checking for releases.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { watchSettingsReads, settingsDrawn } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const words = {
  en: { version: "Version", restart: "Restart", restarting: "Restarting…", failed: "Couldn't restart magpie" },
  zh: { version: "版本", restart: "重启", restarting: "正在重启…", failed: "无法重启 magpie" },
  "zh-TW": { version: "版本", restart: "重啟", restarting: "正在重啟…", failed: "無法重啟 magpie" },
  ja: { version: "バージョン", restart: "再起動", restarting: "再起動中…", failed: "magpie を再起動できませんでした" },
  de: { version: "Version", restart: "Neu starten", restarting: "Neustart…", failed: "magpie konnte nicht neu gestartet werden" },
};

function server(lang, ctl) {
  const settings = {
    theme: "light", lang, tray: "panel", quotaLeft: false, currency: "usd", proxy: "", redact: false, redactWords: [],
    version: "0.1.400", dir: "~/.config/magpie", gateway: "http://127.0.0.1:3425", proxyNow: "none", proxySource: "none",
    visionModels: [], imageGenModels: [], workbuddyCheckins: [], lanURLs: [], fx: { rate: 7.2, at: new Date().toISOString(), stale: false },
  };
  return async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    const json = (data, status) => route.fulfill({ json: data, status: status || 200 });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:${!!ctl.web}};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" }, fx: settings.fx });
    if (url.pathname === "/api/settings") return json(settings);
    if (url.pathname === "/api/restart" && req.method() === "GET") return json({ run: ctl.run });
    if (/^\/api\/(update|whatsnew)(\/|$)/.test(url.pathname)) {
      ctl.releaseRequests.push(url.pathname);
      return json({}, 404);
    }
    if (url.pathname === "/api/restart" && req.method() === "POST") {
      ctl.posts.push(req.postDataJSON());
      if (ctl.fail) return json({ error: "magpie couldn't start again: quit it and open it again" }, 400);
      return route.fulfill({ status: 204, body: "" });
    }
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/groups") return json({ groups: [], models: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    if (!/^\/[\w./-]*$/.test(url.pathname) || url.host !== "magpie.test") return route.fulfill({ status: 404, body: "" });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

async function open(browser, lang, ctl, width) {
  const errors = [];
  const page = await (await browser.newContext({ viewport: { width, height: 700 } })).newPage();
  page.setDefaultTimeout(5000);
  page.setDefaultNavigationTimeout(60000);
  page.on("pageerror", (e) => { if (!/^ResizeObserver loop completed with undelivered notifications/.test(e.message)) errors.push(e.message); });
  await page.route("**/*", server(lang, ctl));
  await watchSettingsReads(page);
  await page.goto("http://magpie.test/?view=settings&tab=about");
  await settingsDrawn(page);
  return { page, errors };
}

const versionRow = (page, lang) => page.locator("#about .row.pref", { has: page.locator(".name", { hasText: words[lang].version }) }).first();
const buttons = (row) => row.locator(".val button").evaluateAll((bs) => bs.map((b) => b.textContent));
const langs = process.env.LANGS ? process.env.LANGS.split(",") : Object.keys(words);
assert.ok(langs.every((lang) => Object.hasOwn(words, lang)), `unsupported LANGS: ${langs}`);

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the Version row restarts magpie as it is", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of langs) {
      const w = words[lang];

      for (const width of [900, 400]) {
        await t.test(`${lang} ${width}px: only Restart is shown, and a click restarts`, async () => {
          const ctl = { posts: [], releaseRequests: [], run: "first" };
          const { page, errors } = await open(browser, lang, ctl, width);
          const row = versionRow(page, lang);
          await row.locator(".val code", { hasText: "0.1.400" }).waitFor();
          assert.deepEqual(await buttons(row), [w.restart]);
          const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
          assert.ok(over <= 0, `the page scrolls sideways by ${over}px`);
          await Promise.all([
            page.waitForResponse((r) => r.url().endsWith("/api/restart") && r.request().method() === "POST"),
            row.locator(".val button", { hasText: w.restart }).click(),
          ]);
          await row.locator(".sub", { hasText: w.restarting }).waitFor();
          assert.deepEqual(ctl.posts, [{ view: "settings" }]);
          assert.deepEqual(ctl.releaseRequests, []);
          assert.ok(await row.locator(".val button").evaluateAll((bs) => bs.every((b) => b.disabled)), "the buttons stay live while it restarts");
          assert.deepEqual(errors, []);
          await page.context().close();
        });
      }

      await t.test(lang + ": in a browser, the page reloads once the next run answers", async () => {
        const ctl = { posts: [], releaseRequests: [], run: "first", web: true };
        const { page, errors } = await open(browser, lang, ctl, 900);
        const row = versionRow(page, lang);
        await row.locator(".val code", { hasText: "0.1.400" }).waitFor();
        const stillFirst = page.waitForResponse((r) => r.url().endsWith("/api/restart") && r.request().method() === "GET" && ctl.posts.length === 1);
        await row.locator(".val button", { hasText: w.restart }).click();
        await row.locator(".sub", { hasText: w.restarting }).waitFor();
        assert.deepEqual(await (await stillFirst).json(), { run: "first" });
        const loaded = page.waitForEvent("load");
        ctl.run = "next";
        await loaded;
        assert.deepEqual(ctl.releaseRequests, []);
        assert.deepEqual(errors, []);
        await page.context().close();
      });

      await t.test(lang + ": a restart that can't be arranged says so", async () => {
        const ctl = { posts: [], releaseRequests: [], run: "first", fail: true };
        const { page, errors } = await open(browser, lang, ctl, 900);
        const row = versionRow(page, lang);
        await row.locator(".val code", { hasText: "0.1.400" }).waitFor();
        await row.locator(".val button", { hasText: w.restart }).click();
        await row.locator(".sub", { hasText: w.failed }).waitFor();
        assert.ok(await row.locator(".val button").evaluateAll((bs) => bs.every((b) => !b.disabled)), "the buttons weren't given back");
        assert.deepEqual(errors, []);
        await page.context().close();
      });

    }
  });
}
