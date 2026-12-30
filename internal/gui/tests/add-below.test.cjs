// Run with Node's test runner and Playwright on the module path; see README.md.
// The catalog of what can be added is under the Providers page's own list
// too, reached by scrolling on past the last provider, not only behind Add
// provider. It has the same provider tiles and editors as the Add sheet,
// and uses the Providers page's search. Check both engines at narrow widths.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { openAdd } = require("./reader.cjs");

const assets = path.resolve(process.env.MAGPIE_ASSETS || path.join(__dirname, "../assets"));

const presets = [
  { id: "openai", name: "OpenAI", icon: "openai", kind: "vendor", chat: "https://api.openai.example.com/v1" },
  { id: "deepseek", name: "DeepSeek", icon: "deepseek", kind: "vendor", chat: "https://api.deepseek.example.com/v1" },
  { id: "openrouter", name: "OpenRouter", icon: "openrouter", kind: "relay", chat: "https://openrouter.example.com/v1" },
];
const many = Array.from({ length: 24 }, (_, i) => ({ id: "p" + i, name: "Provider " + i, icon: "generic", chat: `https://p${i}.example.com/v1`, models: [], agents: [], key: { set: true, masked: "sk-…ab12" } }));

function server(lang, list) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json({ providers: list, presets, excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/gateway/trace") return json({ routes: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const L = {
  en: ["Add a provider", "Subscriptions"],
  zh: ["添加供应商", "订阅"],
  "zh-TW": ["新增供應商", "訂閱"],
  ja: ["プロバイダを追加", "サブスクリプション"],
  de: ["Anbieter hinzufügen", "Abos"],
  ko: ["Provider 추가", "구독"],
};

const settled = (page) => page.evaluate(async () => {
  await Promise.all(document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity).map((a) => a.finished.catch(() => {})));
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
});
// the reader's own wheel until el is where they would stop, a third down the
// page: the page puts back a scroll no one made (scrollOnPurpose)
async function wheelTo(page, el) {
  const view = await page.locator("#view-providers").boundingBox();
  await page.mouse.move(view.x + view.width / 2, view.y + view.height / 2);
  for (let i = 0; i < 20; i++) {
    const [by, at] = await el.evaluate((e) => {
      const v = document.querySelector("#view-providers"), want = e.getBoundingClientRect().top - v.getBoundingClientRect().top - v.clientHeight / 3;
      return [Math.max(-v.scrollTop, Math.min(want, v.scrollHeight - v.clientHeight - v.scrollTop)), v.scrollTop];
    });
    if (Math.abs(by) < 2) break;
    await page.mouse.wheel(0, by);
    await page.waitForFunction((at) => document.querySelector("#view-providers").scrollTop !== at, at);
    await settled(page);
  }
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": what can be added is under the Providers list", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const open = async (lang, width, list = many, height = 760) => {
      const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
      page.setDefaultTimeout(10000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", server(lang, list));
      await page.goto("http://magpie.test/?view=providers");
      // a row of the list's own: the placeholders before it have no id
      await page.locator("#providers .row.provider[data-id]").first().waitFor();
      await settled(page);
      return { page, errors, below: page.locator("#pvBelow"), done: async () => { assert.deepEqual(errors, []); await page.context().close(); } };
    };

    for (const lang of Object.keys(L)) for (const width of [1280, 900, 420]) await t.test(lang + " " + width, async () => {
      const { page, below, done } = await open(lang, width);
      assert.equal(await below.isVisible(), true, "the catalog is under the list");
      const [head, first] = L[lang];
      const got = await below.evaluate((b) => {
        const r = (e) => e.getBoundingClientRect(), list = r(document.querySelector("#providers")), me = r(b), view = document.querySelector("#view-providers");
        const label = b.querySelector(".row-head .label"), tools = b.querySelector(".add-tools");
        return {
          label: label.textContent, kinds: [...b.querySelectorAll(".kind b")].map((x) => x.textContent), names: [...b.querySelectorAll(".tile .n")].map((x) => x.textContent),
          gap: me.top - list.bottom, left: r(label).left - list.left, over: view.scrollWidth - view.clientWidth,
          searches: b.querySelectorAll("input").length,
          tools: [...tools.children].map((x) => x.dataset.pick || x.className), toolsIn: r(tools).right <= me.right + 1 && r(tools).left >= me.left - 1,
          cut: [...b.querySelectorAll(".row-head .label, .add-tools button, .kind b")].filter((x) => x.scrollWidth > x.clientWidth + 1 && getComputedStyle(x).overflow !== "visible").map((x) => x.textContent),
        };
      });
      assert.deepEqual([got.label, got.kinds[0]], [head, first]);
      for (const name of ["OpenAI", "DeepSeek", "OpenRouter"]) assert(got.names.includes(name), name);
      assert(got.gap >= 16, `${got.gap}px under the list`);
      assert(got.over <= 0, "the page doesn't scroll sideways: " + got.over);
      assert.deepEqual([got.searches, got.toolsIn, got.cut], [0, true, []]);
      assert.equal(got.tools[0], "custom");
      assert.equal(got.tools.length, 2);

      await done();
    });

    await t.test("a tile opens its editor and the page stays", async () => {
      const { page, below, done } = await open("en", 1280);
      const tile = below.locator('.tile[data-pick="OpenRouter"]');
      await wheelTo(page, tile);
      const at = () => page.locator("#view-providers").evaluate((v) => v.scrollTop);
      const before = await at();
      await tile.click();
      await page.locator("#modal .editor").waitFor();
      assert.equal(await page.locator("#addSheet").isVisible(), false);
      assert(Math.abs(await at() - before) <= 1, "the page moved");
      await page.keyboard.press("Escape");
      await page.locator("#modal .editor").waitFor({ state: "detached" });
      await settled(page);
      assert(Math.abs(await at() - before) <= 1, "the page moved back");
      assert.equal(await page.evaluate(() => document.activeElement.closest("#pvBelow [data-pick]")?.dataset.pick), "OpenRouter");
      await below.locator('[data-pick="custom"]').click();
      await page.locator("#modal .editor").waitFor();
      await done();
    });

    await t.test("the page's search narrows it, and it goes with nothing found", async () => {
      const { page, below, done } = await open("en", 1280);
      const names = () => below.locator(".tile .n").allTextContents();
      await page.locator("#pvQ").fill("deepseek");
      await page.waitForFunction(() => document.querySelectorAll("#pvBelow .tile").length === 1);
      assert.deepEqual(await names(), ["DeepSeek"]);
      await page.locator("#pvQ").fill("no such provider");
      await below.waitFor({ state: "hidden" });
      await page.locator("#pvQ").fill("");
      await below.waitFor();
      assert((await names()).length > 5);
      await done();
    });

    await t.test("not there with the sheet open, while selecting, or with no provider", async () => {
      const { page, below, done } = await open("en", 1280);
      await openAdd(page);
      await page.locator("#addSheet .tile").first().waitFor();
      assert.equal(await below.isVisible(), false);
      await page.keyboard.press("Escape");
      await page.locator("#addSheet").waitFor({ state: "hidden" });
      await below.waitFor();
      await page.locator("#view-providers").evaluate((v) => v.classList.add("pv-picking"));
      assert.equal(await below.isVisible(), false);
      await done();

      const none = await (await browser.newContext({ viewport: { width: 1280, height: 760 } })).newPage();
      await none.route("**/*", server("en", []));
      await none.goto("http://magpie.test/?view=providers");
      await none.locator("#addSheet .tile").first().waitFor();
      assert.equal(await none.locator("#pvBelow").isVisible(), false);
      await none.context().close();
    });
  });
}
