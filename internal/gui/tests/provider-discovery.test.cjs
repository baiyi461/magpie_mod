// The manual Import… picker is the only way another app's provider comes into
// magpie. Loading a page, opening the Add sheet or importing never probes for
// local configurations on its own, and no discovery hint is drawn. All APIs
// and credentials are fixtures.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { openAdd } = require("./reader.cjs");
const assets = process.env.ASSET_DIR || path.resolve(__dirname, "../assets");
const engines = process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"];
const langs = (process.env.LANGS || "en,zh").split(",");

async function fixture(t, engine, lang) {
  const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 900, height: 800 }, reducedMotion: "reduce" });
  page.setDefaultTimeout(7000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [], posts = [], imported = new Set();
  const probes = { discovery: 0, gets: 0, posts: 0, partner: 0 };
  const provider = (id, name) => ({ id, name, icon: "generic", host: "relay.example", chat: "https://relay.example/v1", models: [], agents: [], key: { set: true, masked: "sk-…1234" } });
  const state = () => ({
    providers: [provider("existing", "Existing Relay"), ...[...imported].map((id) => provider(id, "Alpha Test Relay"))],
    presets: [{ id: "openai", name: "OpenAI", kind: "vendor", icon: "openai", chat: "https://api.openai.example/v1" }],
    excluded: [], gateway: { running: true, window: true },
  });
  const sources = [{
    id: "codex", name: "Codex", path: "/fixture/.codex/config.toml", found: true,
    items: [
      { ref: "alpha", from: "config.toml", fingerprint: "alpha-1", status: "new",
        provider: { id: "alpha", name: "Alpha Test Relay", chat: "https://alpha.example/v1", key: "sk-…1234", models: ["fixture-model"] } },
      { ref: "beta", from: "config.toml", fingerprint: "beta-1", status: "new",
        provider: { id: "beta", name: "Beta Relay", chat: "https://beta.example/v1", key: "sk-…1234", models: ["fixture-model"] } },
    ],
  }];
  page.on("pageerror", (e) => errors.push(e.stack || e.message));
  await page.route("**/*", async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs={lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json(state());
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/partner") { probes.partner++; return route.fulfill({ status: 204, body: "" }); }
    if (url.pathname === "/api/importapps/discovery") { probes.discovery++; return json([]); }
    if (url.pathname === "/api/importapps") {
      if (req.method() === "GET") { probes.gets++; return json(sources); }
      probes.posts++;
      const body = req.postDataJSON();
      posts.push(body);
      for (const p of body.picks || []) if (p.ref === "alpha") imported.add("alpha");
      return json({ added: [...imported].map((id) => id === "alpha" ? "Alpha Test Relay" : id), state: state() });
    }
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    const body = await fs.readFile(file).catch(() => null);
    await (body ? route.fulfill({ body, contentType }) : route.fulfill({ status: 404, body: "" }));
  });
  return { page, errors, posts, probes };
}

for (const engine of engines) {
  for (const lang of langs) {
    test(`${engine} ${lang}: loading and opening Add never probes for local configurations`, async (t) => {
      const { page, errors, probes } = await fixture(t, engine, lang);
      await page.goto("http://magpie.test/?view=providers");
      await page.locator('#providers .row[data-id="existing"]').waitFor();
      assert.equal(await page.locator("#providerDiscovery").count(), 0, "no discovery hint is drawn");
      assert.deepEqual([probes.discovery, probes.gets, probes.posts, probes.partner], [0, 0, 0, 0]);

      await openAdd(page);
      await page.locator("#addSheet").waitFor();
      await page.locator("#addSheet .find").fill("OpenAI");
      assert.deepEqual([probes.discovery, probes.gets, probes.posts, probes.partner], [0, 0, 0, 0], "the Add sheet does not probe imports");

      await page.reload();
      await page.locator('#providers .row[data-id="existing"]').waitFor();
      assert.equal(await page.locator("#providerDiscovery").count(), 0);
      assert.deepEqual([probes.discovery, probes.gets, probes.posts, probes.partner], [0, 0, 0, 0], "reloading probes nothing");
      assert.deepEqual(errors, []);
    });

    test(`${engine} ${lang}: Import… opens the manual picker and imports only the chosen row`, async (t) => {
      const { page, errors, posts, probes } = await fixture(t, engine, lang);
      await page.goto("http://magpie.test/?view=providers");
      await page.locator('#providers .row[data-id="existing"]').waitFor();
      await openAdd(page);
      await page.locator("#addSheet .add-tools").waitFor();
      const importName = await page.evaluate(() => t("Import…"));
      await page.getByRole("button", { name: importName, exact: true }).click();
      const picker = page.locator("#modal .importapps");
      await picker.locator(".approw").first().waitFor();
      assert.equal(probes.gets, 1, "the picker reads sources only when opened");
      assert.equal(probes.discovery, 0);
      assert.deepEqual(posts, []);

      await picker.locator(".approw", { hasText: "Beta Relay" }).locator("input").uncheck();
      const posted = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/importapps" && r.request().method() === "POST");
      await picker.locator(".bar .primary").click();
      await posted;
      await page.waitForFunction(() => !importingApps);
      assert.deepEqual(errors, []);
      assert.equal(posts.length, 1);
      assert.deepEqual(posts[0].picks.map((p) => p.ref), ["alpha"]);
      await page.locator('#providers .row[data-id="alpha"]').waitFor();
      await page.locator("#addSheet").waitFor({ state: "hidden" });
      assert.equal(await page.locator("#providerDiscovery").count(), 0);
      assert.equal(probes.discovery, 0, "a manual import never starts a discovery probe");
      assert.deepEqual(errors, []);
    });
  }
}
