package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/library"
)

func TestLibraryClaudePluginToggleRoute(t *testing.T) {
	h := sandboxHome(t)
	instPath := filepath.Join(h, ".claude", "plugins", "installed_plugins.json")
	if err := os.MkdirAll(filepath.Dir(instPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(instPath, []byte(`{
  "version": 2,
  "plugins": {
    "fmt@acme": [{"scope": "user", "version": "1.0.0"}],
    "proj@acme": [{"scope": "project", "version": "0.5.0"}]
  }
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := Handler(nil, nil)
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest("POST", "/api/library/plugins/claude-on", strings.NewReader(body)))
		return rec
	}

	rec := post(`{"name":"fmt@acme","on":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable fmt@acme: %d %s", rec.Code, rec.Body)
	}
	var got struct {
		ClaudeInstalled []library.ClaudePluginView `json:"claudeInstalled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.ClaudeInstalled) != 2 {
		t.Fatalf("claudeInstalled = %+v, want 2 entries", got.ClaudeInstalled)
	}
	if got.ClaudeInstalled[0] != (library.ClaudePluginView{ID: "fmt@acme", On: true, Version: "1.0.0", ProjectOnly: false}) {
		t.Errorf("fmt@acme = %+v", got.ClaudeInstalled[0])
	}
	if got.ClaudeInstalled[1] != (library.ClaudePluginView{ID: "proj@acme", On: false, Version: "0.5.0", ProjectOnly: true}) {
		t.Errorf("proj@acme = %+v", got.ClaudeInstalled[1])
	}

	rec = post(`{"name":"fmt@acme","on":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable fmt@acme: %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ClaudeInstalled[0].On {
		t.Errorf("expected fmt@acme off, got %+v", got.ClaudeInstalled[0])
	}

	rec = post(`{"name":"proj@acme","on":true}`)
	if rec.Code == http.StatusOK {
		t.Fatalf("expected error toggling project-only plugin, got 200: %s", rec.Body)
	}
}
