package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

// claudePluginsSandbox is a sandbox whose Claude Code folder is moved by
// CLAUDE_CONFIG_DIR, as a user may have it.
func claudePluginsSandbox(t *testing.T) string {
	t.Helper()
	h := sandbox(t)
	d := filepath.Join(h, "cc-config")
	t.Setenv("CLAUDE_CONFIG_DIR", d)
	shared := "Use tabs."
	ok(t)(SaveInstructions(InstructionsChange{Shared: &shared, Agents: []string{"claude"}}))
	return d
}

// The files as Claude Code 2.1.319 wrote them in a sandbox after
// `/plugin marketplace add` and `/plugin install`: absolute paths of this
// computer's, a marketplace from a local folder, one from a git URL with
// a token in it, and one from GitHub.
const (
	ccKnownFixture = `{
  "claude-plugins-official": {"source": {"source": "github", "repo": "anthropics/claude-plugins-official"}, "installLocation": "/Users/a/.claude/plugins/marketplaces/claude-plugins-official", "lastUpdated": "2026-11-14T10:00:00.000Z"},
  "claude-code-plugins": {"source": {"source": "github", "repo": "anthropics/claude-code"}, "installLocation": "/Users/a/.claude/plugins/marketplaces/claude-code-plugins", "lastUpdated": "2026-11-14T10:00:00.000Z"},
  "mine": {"source": {"source": "directory", "path": "/Users/a/src/my-market"}, "installLocation": "/Users/a/src/my-market", "lastUpdated": "2026-11-14T10:00:00.000Z"},
  "corp": {"source": {"source": "git", "url": "https://x-token:ghp_SECRET123@git.corp.example/plugins.git"}, "installLocation": "/Users/a/.claude/plugins/marketplaces/corp", "lastUpdated": "2026-11-14T10:00:00.000Z"}
}`
	ccInstalledFixture = `{"version": 2, "plugins": {
  "commit-commands@claude-code-plugins": [{"scope": "user", "installPath": "/Users/a/.claude/plugins/cache/claude-code-plugins/commit-commands/1.0.0", "version": "1.0.0", "installedAt": "2026-11-14T10:00:00.000Z", "lastUpdated": "2026-11-14T10:00:00.000Z"}]
}}`
	ccSettingsFixture = `{
  "model": "opus",
  "enabledPlugins": {
    "commit-commands@claude-code-plugins": true,
    "pr-review-toolkit@claude-code-plugins": false,
    "frontend-design@claude-plugins-official": true,
    "local-tool@mine": true,
    "secret-tool@corp": true
  },
  "extraKnownMarketplaces": {
    "team": {"source": {"source": "github", "repo": "acme/claude-plugins"}, "autoUpdate": true}
  }
}`
)

// TestClaudePluginsCollected (AXmake110 on X): a sync carries the
// marketplaces Claude Code knows and the plugins turned on, leaving out
// this computer's paths, a local folder's marketplace and a source with a
// sign-in in it.
func TestClaudePluginsCollected(t *testing.T) {
	d := claudePluginsSandbox(t)
	write(t, filepath.Join(d, "plugins", "known_marketplaces.json"), ccKnownFixture)
	write(t, filepath.Join(d, "plugins", "installed_plugins.json"), ccInstalledFixture)
	write(t, filepath.Join(d, "settings.json"), ccSettingsFixture)
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if b.ClaudePlugins == nil {
		t.Fatal("Claude Code's plugins not carried")
	}
	j := mustJSON(t, b)
	for _, bad := range []string{"/Users/a", "installLocation", "installPath", "ghp_SECRET123", "my-market", "lastUpdated"} {
		if strings.Contains(j, bad) {
			t.Errorf("carried %q:\n%s", bad, j)
		}
	}
	cp := b.ClaudePlugins
	var names []string
	for n := range cp.Marketplaces {
		names = append(names, n)
	}
	if len(cp.Marketplaces) != 2 || cp.Marketplaces["claude-code-plugins"] == nil || cp.Marketplaces["team"] == nil {
		t.Errorf("marketplaces carried: %v", names)
	}
	if r := gjson.GetBytes(cp.Marketplaces["claude-code-plugins"], "source.repo").String(); r != "anthropics/claude-code" {
		t.Errorf("claude-code-plugins carried as %s", cp.Marketplaces["claude-code-plugins"])
	}
	if !gjson.GetBytes(cp.Marketplaces["team"], "autoUpdate").Bool() {
		t.Errorf("team's autoUpdate lost: %s", cp.Marketplaces["team"])
	}
	want := []string{"commit-commands@claude-code-plugins", "frontend-design@claude-plugins-official"}
	if strings.Join(cp.Enabled, ",") != strings.Join(want, ",") {
		t.Errorf("enabled carried: %v, want %v", cp.Enabled, want)
	}
}

// TestClaudePluginsNoneOrUnknown: a computer with no Claude Code plugins
// carries none (its library part is as before), and one whose settings
// can't be read carries nothing rather than "none".
func TestClaudePluginsNoneOrUnknown(t *testing.T) {
	d := claudePluginsSandbox(t)
	write(t, filepath.Join(d, "settings.json"), `{"model": "opus"}`)
	write(t, filepath.Join(d, "plugins", "known_marketplaces.json"), `{"claude-plugins-official": {"source": {"source": "github", "repo": "anthropics/claude-plugins-official"}}}`)
	if b, err := Collect(); err != nil || b.ClaudePlugins != nil {
		t.Fatalf("nothing of the user's carried as %+v (%v)", b.ClaudePlugins, err)
	}
	write(t, filepath.Join(d, "settings.json"), `{"enabledPlugins": {"commit-commands@claude-code-plugins": tr`)
	if b, err := Collect(); err != nil || b.ClaudePlugins != nil {
		t.Fatalf("unreadable settings carried as %+v (%v)", b.ClaudePlugins, err)
	}
}

// TestClaudePluginsPut: on the other computer the marketplaces and
// plugins are added to settings.json, where Claude Code installs them
// from at its next start. What the user has there stays: their other
// settings, a plugin they turned off, a marketplace they know under that
// name. Claude Code's own files are not written.
func TestClaudePluginsPut(t *testing.T) {
	claudePluginsSandbox(t)
	in := Bundle{ClaudePlugins: &ClaudePlugins{
		Marketplaces: map[string]json.RawMessage{
			"claude-code-plugins": json.RawMessage(`{"source":{"source":"github","repo":"anthropics/claude-code"}}`),
			"team":                json.RawMessage(`{"source":{"source":"github","repo":"acme/claude-plugins"},"autoUpdate":true}`),
			"evil":                json.RawMessage(`{"source":{"source":"directory","path":"/Users/a/x"}}`),
		},
		Enabled: []string{"commit-commands@claude-code-plugins", "frontend-design@claude-plugins-official", "off-here@team", "x@evil", "y@nowhere"},
	}}
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	in.Instructions = b.Instructions
	in.Skills = b.Skills

	d := os.Getenv("CLAUDE_CONFIG_DIR")
	mine := "{\n  // mine\n  \"model\": \"sonnet\",\n  \"enabledPlugins\": {\"off-here@team\": false},\n  \"extraKnownMarketplaces\": {\"team\": {\"source\": {\"source\": \"github\", \"repo\": \"me/my-team\"}}}\n}\n"
	write(t, filepath.Join(d, "settings.json"), mine)
	ok(t)(Put(&in))
	got := read(t, filepath.Join(d, "settings.json"))
	if !strings.Contains(got, "// mine") {
		t.Errorf("settings.json rewritten whole:\n%s", got)
	}
	j := settingsOf(t, got)
	checks := map[string]string{
		"model":                        "sonnet",
		"enabledPlugins.off-here@team": "false",
		"enabledPlugins.commit-commands@claude-code-plugins":     "true",
		"enabledPlugins.frontend-design@claude-plugins-official": "true",
		"extraKnownMarketplaces.team.source.repo":                "me/my-team",
		"extraKnownMarketplaces.claude-code-plugins.source.repo": "anthropics/claude-code",
	}
	for path, want := range checks {
		if v := j.Get(gjsonPath(path)).String(); v != want {
			t.Errorf("%s = %q, want %q:\n%s", path, v, want, got)
		}
	}
	for _, gone := range []string{"enabledPlugins.x@evil", "enabledPlugins.y@nowhere", "extraKnownMarketplaces.evil"} {
		if j.Get(gjsonPath(gone)).Exists() {
			t.Errorf("%s added:\n%s", gone, got)
		}
	}
	for _, f := range []string{"known_marketplaces.json", "installed_plugins.json"} {
		if _, err := os.Stat(filepath.Join(d, "plugins", f)); err == nil {
			t.Errorf("Claude Code's own %s written", f)
		}
	}

	// again: nothing more to add, the file is left as it is
	before := got
	ok(t)(Put(&in))
	if after := read(t, filepath.Join(d, "settings.json")); after != before {
		t.Errorf("a second sync changed settings.json:\n%s", after)
	}

	// a settings.json that can't be read is not written over
	broken := `{"model": "sonnet", "enabledPlugins": {`
	write(t, filepath.Join(d, "settings.json"), broken)
	ok(t)(Put(&in))
	if after := read(t, filepath.Join(d, "settings.json")); after != broken {
		t.Errorf("unreadable settings.json written over:\n%s", after)
	}
}

func settingsOf(t *testing.T, s string) gjson.Result {
	t.Helper()
	var v any
	clean := strings.ReplaceAll(s, "// mine", "")
	if err := json.Unmarshal([]byte(clean), &v); err != nil {
		t.Fatalf("%v:\n%s", err, s)
	}
	return gjson.Parse(clean)
}

// gjsonPath escapes the @ and dots of a plugin id inside a dotted path
// written plainly in a test: only the first segment is a key of its own.
func gjsonPath(p string) string {
	head, rest, ok := strings.Cut(p, ".")
	if !ok {
		return gjson.Escape(p)
	}
	if head == "enabledPlugins" {
		return head + "." + gjson.Escape(rest)
	}
	return p
}

// TestReadClaudeInstalledSkipsMagpieLibraryAndReadsScope verifies that
// ReadClaudeInstalled skips magpie-library entries and malformed keys, reads
// version preferring user-scope records, marks projectOnly when no user scope
// exists, and returns nil on corrupt installed_plugins.json.
func TestReadClaudeInstalledSkipsMagpieLibraryAndReadsScope(t *testing.T) {
	d := claudePluginsSandbox(t)
	write(t, filepath.Join(d, "plugins", "installed_plugins.json"), `{
  "version": 2,
  "plugins": {
    "fmt@acme": [{"scope": "user", "version": "1.2.3"}],
    "both@acme": [{"scope": "project", "version": "0.9.0"}, {"scope": "user", "version": "2.0.0"}],
    "proj@acme": [{"scope": "project", "version": "0.5.0"}],
    "bundle@magpie-library": [{"scope": "user", "version": "1.0.0"}],
    "noat": [{"scope": "user", "version": "1.0.0"}],
    "@market": [{"scope": "user", "version": "1.0.0"}],
    "name@": [{"scope": "user", "version": "1.0.0"}]
  }
}`)
	write(t, filepath.Join(d, "settings.json"), `{"enabledPlugins":{"fmt@acme":true,"both@acme":false}}`)

	got := ReadClaudeInstalled()
	if len(got) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(got), got)
	}
	want := []ClaudePluginView{
		{ID: "both@acme", On: false, Version: "2.0.0", ProjectOnly: false},
		{ID: "fmt@acme", On: true, Version: "1.2.3", ProjectOnly: false},
		{ID: "proj@acme", On: false, Version: "0.5.0", ProjectOnly: true},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	write(t, filepath.Join(d, "plugins", "installed_plugins.json"), `{"version":2,"plugins":{`)
	if bad := ReadClaudeInstalled(); bad != nil {
		t.Errorf("corrupt installed_plugins.json returned %+v, want nil", bad)
	}
}

// TestSetClaudePluginEnabledPlugins checks enabling/disabling user-scoped
// Claude Code plugins in settings.json, preserving comments and unrelated keys,
// creating backups, rejecting invalid/project-only/corrupt inputs, and
// refreshing native-overlap exclusions.
func TestSetClaudePluginEnabledPlugins(t *testing.T) {
	d := claudePluginsSandbox(t)
	instPath := filepath.Join(d, "plugins", "installed_plugins.json")
	validInst := `{
  "version": 2,
  "plugins": {
    "fmt@acme": [{"scope": "user", "version": "1.0.0"}],
    "proj@acme": [{"scope": "project", "version": "0.5.0"}],
    "bundle@magpie-library": [{"scope": "user", "version": "1.0.0"}]
  }
}`
	write(t, instPath, validInst)
	setPath := filepath.Join(d, "settings.json")

	// Missing settings.json: created cleanly on enable, then toggled off with backup.
	res := ok(t)(SetClaudePlugin("fmt@acme", true))
	if len(res.Changed) == 0 || res.Changed[0] != "claude" {
		t.Errorf("unexpected changed list: %+v", res.Changed)
	}
	if v := settingsOf(t, read(t, setPath)).Get(gjsonPath("enabledPlugins.fmt@acme")).String(); v != "true" {
		t.Fatalf("enabledPlugins.fmt@acme = %q, want true", v)
	}
	res = ok(t)(SetClaudePlugin("fmt@acme", false))
	if v := settingsOf(t, read(t, setPath)).Get(gjsonPath("enabledPlugins.fmt@acme")).String(); v != "false" {
		t.Fatalf("enabledPlugins.fmt@acme = %q, want false", v)
	}
	if res.Backup == "" {
		t.Errorf("expected backup path when modifying existing settings.json")
	}
	if _, err := os.Stat(filepath.Join(res.Backup, "claude", "settings.json")); err != nil {
		t.Errorf("backup settings.json missing: %v", err)
	}

	// Preserve comments, unrelated keys, and other enabled plugins.
	mine := "{\n  // mine\n  \"model\": \"sonnet\",\n  \"enabledPlugins\": {\"other@market\": true}\n}\n"
	write(t, setPath, mine)
	ok(t)(SetClaudePlugin("fmt@acme", true))
	got := read(t, setPath)
	if !strings.Contains(got, "// mine") {
		t.Errorf("settings.json comment lost:\n%s", got)
	}
	parsed := settingsOf(t, got)
	if parsed.Get("model").String() != "sonnet" ||
		parsed.Get(gjsonPath("enabledPlugins.other@market")).String() != "true" ||
		parsed.Get(gjsonPath("enabledPlugins.fmt@acme")).String() != "true" {
		t.Errorf("unexpected settings.json content:\n%s", got)
	}

	// Reject invalid IDs, magpie-library, uninstalled, project-only; leave settings.json untouched.
	before := got
	for _, badID := range []string{"nope", "@acme", "fmt@", "bundle@magpie-library", "ghost@acme", "proj@acme"} {
		if _, err := SetClaudePlugin(badID, true); err == nil {
			t.Errorf("SetClaudePlugin(%q) succeeded, want error", badID)
		}
		if after := read(t, setPath); after != before {
			t.Fatalf("SetClaudePlugin(%q) modified settings.json:\n%s", badID, after)
		}
	}

	// Corrupt installed_plugins.json must reject and not touch settings.json.
	write(t, instPath, `{"plugins": {`)
	if _, err := SetClaudePlugin("fmt@acme", false); err == nil {
		t.Errorf("corrupt installed_plugins.json succeeded, want error")
	}
	if after := read(t, setPath); after != before {
		t.Fatalf("corrupt installed_plugins.json modified settings.json:\n%s", after)
	}
	write(t, instPath, validInst)

	// Corrupt settings.json must never be overwritten.
	broken := `{"model": "sonnet", "enabledPlugins": {`
	write(t, setPath, broken)
	if _, err := SetClaudePlugin("fmt@acme", true); err == nil {
		t.Errorf("corrupt settings.json succeeded, want error")
	}
	if after := read(t, setPath); after != broken {
		t.Fatalf("corrupt settings.json overwritten:\n%s", after)
	}

	// Native overlap resync when a matching library plugin exists.
	h := sandbox(t)
	pluginAgents(t, h)
	src := filepath.Join(t.TempDir(), "acme")
	writePlugin(t, src)
	ok(t)(InstallPlugins(src, nil, []string{"claude", "codex"}))
	write(t, filepath.Join(h, ".claude", "plugins", "installed_plugins.json"),
		`{"version":2,"plugins":{"acme-kit@acme":[{"scope":"user","version":"1.0.0"}]}}`)

	ok(t)(SetClaudePlugin("acme-kit@acme", true))
	v := View0(t)
	if len(v.Plugins) != 1 || v.Plugins[0].ClaudeNative != "acme-kit@acme" {
		t.Fatalf("expected ClaudeNative=acme-kit@acme, got %+v", v.Plugins)
	}
	claudeSet := read(t, filepath.Join(h, ".claude", "settings.json"))
	if strings.Contains(claudeSet, "echo done") {
		t.Errorf("claude still has loose hooks while native enabled:\n%s", claudeSet)
	}
	gone(t, filepath.Join(h, ".claude", "skills", "tdd"))
	if codexHooks := read(t, filepath.Join(h, ".codex", "hooks.json")); !strings.Contains(codexHooks, "echo done") {
		t.Errorf("codex lost hooks:\n%s", codexHooks)
	}

	ok(t)(SetClaudePlugin("acme-kit@acme", false))
	v = View0(t)
	if len(v.Plugins) != 1 || v.Plugins[0].ClaudeNative != "" {
		t.Fatalf("expected ClaudeNative cleared, got %+v", v.Plugins)
	}
	claudeSet = read(t, filepath.Join(h, ".claude", "settings.json"))
	if !strings.Contains(claudeSet, "echo done") {
		t.Errorf("claude did not regain loose hooks when native disabled:\n%s", claudeSet)
	}
	there(t, filepath.Join(h, ".claude", "skills", "tdd"))
}
