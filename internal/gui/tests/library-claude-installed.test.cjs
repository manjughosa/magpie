// Run with Node's test runner and Playwright on the module path; see README.md.
// Claude Code's own user-installed plugins (claudeInstalled) show on the
// Claude plugins tab even when the library has no plugin bundles or projects,
// omit projectOnly items, render version tags and /api/library/native parts,
// toggle via POST /api/library/plugins/claude-on, and filter with the search
// input. In all five languages, both engines, at 980px and 380px. No
// backend: the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { openLibTab } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/ada";
const NATIVE = [{
  agent: "claude", agentName: "Claude Code", name: "fmt@acme", version: "1.2.3", source: "acme", scope: "user",
  dir: `${HOME}/.claude/plugins/cache/acme/fmt/1.2.3`, enabled: false, loaded: "unknown",
  parts: [
    { kind: "skill", name: "fix-skill", detail: "A fixture skill" },
    { kind: "hook", name: "SessionStart", detail: "/usr/bin/true" },
    { kind: "subagent", name: "fix-agent", detail: "A fixture agent" },
  ],
}];

const lib = (on) => ({
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  agents: [{ id: "claude", name: "Claude Code", icon: "", skills: `${HOME}/.claude/skills` }],
  instructions: { agents: [], sets: [] }, foundServers: [], projects: [], foundSkills: [], skills: [], servers: [],
  plugins: [],
  claudeInstalled: [
    { id: "fmt@acme", on, version: "1.2.3" },
    { id: "lint@acme", on: true, version: "v2.0.0" },
    { id: "proj@acme", on: false, version: "0.5.0", projectOnly: true },
  ],
});

function server(lang, calls) {
  let fmtOn = false;
  let nativeCalls = 0;
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return route.fulfill({ json: { agents: [], profiles: [], settings: { lang, theme: "light" } } });
    if (url.pathname === "/api/plugins") return route.fulfill({ json: { plugins: [] } });
    if (url.pathname === "/api/library") return route.fulfill({ json: lib(fmtOn) });
    if (url.pathname === "/api/library/native") {
      nativeCalls++;
      calls.push(["native", nativeCalls]);
      return route.fulfill({ json: NATIVE.map((n) => ({ ...n, enabled: fmtOn })) });
    }
    if (url.pathname === "/api/library/plugins/claude-on") {
      const b = req.postDataJSON();
      calls.push(["claude-on", b]);
      if (b.name === "fmt@acme") fmtOn = !!b.on;
      return route.fulfill({ json: { ...lib(fmtOn), result: { changed: ["claude"], problems: [] } } });
    }
    if (url.pathname === "/api/library/market/claude") return route.fulfill({ json: { items: [] } });
    if (url.pathname === "/api/usage/quotas") return route.fulfill({ json: [] });
    if (url.pathname === "/api/groups") return route.fulfill({ json: { groups: [] } });
    if (url.pathname === "/api/providers") return route.fulfill({ json: { providers: [], gateway: { running: true } } });
    if (url.pathname.startsWith("/api/")) return route.fulfill({ json: {} });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

const words = {
  en: {
    tab: "Claude plugins", heading: "Installed in Claude Code",
    parts: "Skills: fix-skill · Hooks: SessionStart · Subagents: fix-agent",
    on: "fmt@acme is on in Claude Code: Claude Code loads it when it next starts",
    off: "fmt@acme is off in Claude Code: Claude Code stops loading it when it next starts",
  },
  zh: {
    tab: "Claude 插件", heading: "已安装在 Claude Code 中",
    parts: "技能：fix-skill · Hooks：SessionStart · 子代理：fix-agent",
    on: "fmt@acme 已在 Claude Code 中开启：Claude Code 下次启动时加载",
    off: "fmt@acme 已在 Claude Code 中关闭：Claude Code 下次启动时不再加载",
  },
  "zh-TW": {
    tab: "Claude 外掛", heading: "已安裝在 Claude Code 中",
    parts: "技能：fix-skill · Hooks：SessionStart · 子代理：fix-agent",
    on: "fmt@acme 已在 Claude Code 中開啟：Claude Code 下次啟動時載入",
    off: "fmt@acme 已在 Claude Code 中關閉：Claude Code 下次啟動時不再載入",
  },
  ja: {
    tab: "Claude プラグイン", heading: "Claude Code にインストール済み",
    parts: "スキル: fix-skill · フック: SessionStart · サブエージェント: fix-agent",
    on: "Claude Code で fmt@acme をオンにしました。Claude Code の次回起動時に読み込まれます",
    off: "Claude Code で fmt@acme をオフにしました。Claude Code の次回起動時から読み込まれなくなります",
  },
  de: {
    tab: "Claude-Plugins", heading: "In Claude Code installiert",
    parts: "Skills: fix-skill · Hooks: SessionStart · Subagenten: fix-agent",
    on: "fmt@acme ist in Claude Code an: Claude Code lädt es beim nächsten Start",
    off: "fmt@acme ist in Claude Code aus: Claude Code lädt es beim nächsten Start nicht mehr",
  },
};

const statusIs = async (page, want) => {
  await page.waitForFunction((want) => document.querySelector("#status").textContent === want, want).catch(() => {});
  assert.equal(await page.locator("#status").textContent(), want);
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": Claude Code's user-installed plugins list, toggle and filter on the Claude plugins tab", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: process.env.PLAYWRIGHT_CHANNEL || "chromium" }));
    const errors = [];
    t.after(async () => {
      if (errors.length) console.log(errors);
      await browser.close();
    });
    for (const lang of Object.keys(words)) for (const width of [980, 380]) {
      await t.test(`${lang} at ${width}px`, async () => {
        const w = words[lang], calls = [];
        const ctx = await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" });
        const page = await ctx.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, calls));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        const v = page.locator("#view-library");
        await openLibTab(page, w.tab);

        const sec = v.locator(".lib-claude-installed");
        await sec.waitFor();
        assert.equal(await sec.locator(".lib-claude-installed-head .label").textContent(), w.heading);
        assert.equal(await v.locator(".lib-empty").count(), 0);

        const rows = sec.locator(".lib-claude-row");
        assert.equal(await rows.count(), 2);
        assert.deepEqual(await rows.evaluateAll((rs) => rs.map((r) => r.dataset.id)), ["fmt@acme", "lint@acme"]);
        const row = (id) => sec.locator(`.lib-claude-row[data-id="${id}"]`);
        assert.equal(await row("proj@acme").count(), 0);

        assert.deepEqual(await row("fmt@acme").locator(".lib-tag").allTextContents(), ["v1.2.3"]);
        assert.deepEqual(await row("lint@acme").locator(".lib-tag").allTextContents(), ["v2.0.0"]);
        assert.equal(await row("fmt@acme").evaluate((e) => e.classList.contains("off")), true);
        assert.equal(await row("lint@acme").evaluate((e) => e.classList.contains("off")), false);
        assert.equal(await row("fmt@acme").getByRole("switch").getAttribute("aria-checked"), "false");
        assert.equal(await row("lint@acme").getByRole("switch").getAttribute("aria-checked"), "true");

        await row("fmt@acme").locator(".lib-claude-parts").waitFor();
        assert.equal(await row("fmt@acme").locator(".lib-claude-parts").textContent(), w.parts);

        // Toggle on
        await row("fmt@acme").getByRole("switch").click();
        await statusIs(page, w.on);
        assert.equal(await row("fmt@acme").getByRole("switch").getAttribute("aria-checked"), "true");
        assert.equal(await row("fmt@acme").evaluate((e) => e.classList.contains("off")), false);
        await page.waitForFunction(() => true);
        assert(calls.filter((c) => c[0] === "native").length >= 2, "expected /api/library/native refresh after toggle");

        // Toggle off
        await row("fmt@acme").getByRole("switch").click();
        await statusIs(page, w.off);
        assert.equal(await row("fmt@acme").getByRole("switch").getAttribute("aria-checked"), "false");
        assert.equal(await row("fmt@acme").evaluate((e) => e.classList.contains("off")), true);

        // Search filters rows and hides section when nothing matches
        const find = v.locator('.mk[data-market="claude"] input[data-lib="market-claude"]');
        await find.fill("fmt");
        assert.deepEqual(await rows.evaluateAll((rs) => rs.filter((r) => !r.hidden).map((r) => r.dataset.id)), ["fmt@acme"]);
        await find.fill("zzz");
        assert.equal(await sec.isHidden(), true);
        await find.fill("");
        assert.equal(await sec.isHidden(), false);
        assert.equal(await rows.evaluateAll((rs) => rs.filter((r) => !r.hidden).length), 2);

        assert.deepEqual(calls.filter((c) => c[0] === "claude-on"), [
          ["claude-on", { name: "fmt@acme", on: true }],
          ["claude-on", { name: "fmt@acme", on: false }],
        ]);
        const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        assert(over <= 0, `the page scrolls sideways by ${over}px`);
        await ctx.close();
      });
    }
    assert.deepEqual(errors, []);
  });
}
