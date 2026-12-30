const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const { test } = require("node:test");

const source = fs.readFileSync(path.join(__dirname, "../assets/versionrow.js"), "utf8");

function setup(context) {
  const status = { hidden: true, textContent: "" };
  const button = { disabled: false, classList: { add() {}, remove() {} } };
  const row = { isConnected: true, querySelector: () => status };
  const ctx = { window: {}, mode: "window", view: "settings", web: false, t: (s) => s, ...context };
  vm.runInNewContext(source, ctx);
  return { status, button, restart: () => ctx.window.restartSelf(row, button) };
}

test("native restart uses only the local restart endpoint and blocks a second click", async () => {
  const calls = [];
  let finish;
  const { button, status, restart } = setup({ api: (path, body) => {
    calls.push([path, body.view]);
    return new Promise((resolve) => { finish = resolve; });
  } });
  const pending = restart();
  await restart();
  assert.deepEqual(calls, [["restart", "settings"]]);
  assert.equal(button.disabled, true);
  assert.equal(status.textContent, "Restarting…");
  finish();
  await pending;
});

test("web restart reloads after a different run, without asking for a release", async () => {
  const calls = [];
  const runs = ["old", "new"];
  let reloads = 0;
  const { restart } = setup({
    web: true,
    api: async (path, body) => { calls.push([path, body?.view]); return { run: "old" }; },
    setTimeout: (go) => go(),
    fetch: async (path) => {
      assert.equal(path, "api/restart");
      return { ok: true, json: async () => ({ run: runs.shift() }) };
    },
    location: { reload() { reloads++; } },
  });
  await restart();
  assert.deepEqual(calls, [["restart", undefined], ["restart", "settings"]]);
  assert.equal(runs.length, 0);
  assert.equal(reloads, 1);
});

test("an unsuccessful restart gives the button back", async () => {
  const { button, status, restart } = setup({ api: async () => { throw new Error("unavailable"); } });
  await restart();
  assert.equal(button.disabled, false);
  assert.match(status.textContent, /^Couldn't restart magpie/);
});
