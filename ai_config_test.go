package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateTileMCUConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TILEMCU_CONFIG_DIR", dir)
	t.Setenv("TILEMCU_AI_ENDPOINT", "")
	t.Setenv("TILEMCU_AI_KEY", "")
	t.Setenv("TILEMCU_AI_MODEL", "")
	return dir
}

func TestAIConfigBuiltinAndCustomIsolation(t *testing.T) {
	dir := isolateTileMCUConfig(t)
	builtin := builtinAIConfig()
	if builtin.Endpoint == "" || builtin.Model == "" {
		t.Fatalf("built-in AI config is incomplete")
	}
	if builtin.Model != "Xing4.1-Preview" {
		t.Fatalf("built-in model = %q, want current saved model Xing4.1-Preview", builtin.Model)
	}
	cfg, src := LoadAIConfigWithSource()
	if src != "builtin" || !aiConfigSame(cfg, builtin) {
		t.Fatalf("fresh install should use built-in config, source=%q", src)
	}
	if d := userAIConfigDraft(); d.Endpoint != "" || d.Model != "" || d.APIKey != "" {
		t.Fatalf("built-in values must not leak into settings draft: endpoint/model set=%v", d.Endpoint != "")
	}

	path := filepath.Join(dir, "ai.json")
	writeJSON := func(v AIConfig) {
		t.Helper()
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// User changed endpoint/model but has not supplied their own key: the
	// built-in key must not be reused for the custom endpoint.
	writeJSON(AIConfig{Endpoint: "https://custom.example/v1/chat/completions", Model: "my-model"})
	cfg, src = LoadAIConfigWithSource()
	if src != "user" || cfg.Endpoint != "https://custom.example/v1/chat/completions" || cfg.Model != "my-model" {
		t.Fatalf("custom override not loaded: source=%q endpoint=%q model=%q", src, cfg.Endpoint, cfg.Model)
	}
	if cfg.APIKey != "" {
		t.Fatalf("built-in API key leaked into custom config")
	}

	// Legacy builds copied the built-in key into ai.json when only the model
	// was edited; that copied key must be dropped rather than sent elsewhere.
	writeJSON(AIConfig{Endpoint: "https://custom.example/v1/chat/completions", Model: "my-model", APIKey: builtin.APIKey})
	cfg, src = LoadAIConfigWithSource()
	if src != "user" || cfg.APIKey != "" {
		t.Fatalf("legacy copied built-in key was not dropped (source=%q)", src)
	}
	if d := userAIConfigDraft(); d.APIKey != "" {
		t.Fatalf("legacy copied built-in key leaked into settings draft")
	}

	// An exact copy of the built-in config (as old versions wrote on save)
	// behaves as built-in and never exposes the key in the draft.
	writeJSON(builtin)
	cfg, src = LoadAIConfigWithSource()
	if src != "builtin" || !aiConfigSame(cfg, builtin) {
		t.Fatalf("exact built-in copy should resolve as builtin, source=%q", src)
	}
	if d := userAIConfigDraft(); d.APIKey != "" || d.Endpoint != "" || d.Model != "" {
		t.Fatalf("exact built-in copy leaked into settings draft")
	}

	// Saving a real custom config works and is used exclusively.
	custom := AIConfig{Endpoint: "https://custom.example/v1/chat/completions", Model: "my-model", APIKey: "my-own-user-key"}
	if err := SaveAIConfig(custom); err != nil {
		t.Fatalf("SaveAIConfig(custom): %v", err)
	}
	cfg, src = LoadAIConfigWithSource()
	if src != "user" || !aiConfigSame(cfg, custom) {
		t.Fatalf("custom config not active after save: source=%q", src)
	}
	if d := userAIConfigDraft(); !aiConfigSame(d, custom) {
		t.Fatalf("settings draft should be the user's own config")
	}

	// The built-in key cannot be persisted onto disk under a custom config.
	if builtin.APIKey != "" {
		bad := AIConfig{Endpoint: custom.Endpoint, Model: "other", APIKey: builtin.APIKey}
		if err := SaveAIConfig(bad); err == nil {
			t.Fatalf("SaveAIConfig should reject reusing the built-in key for a custom config")
		}
	}

	// Saving a config identical to built-in clears the override file.
	if err := SaveAIConfig(builtin); err != nil {
		t.Fatalf("SaveAIConfig(builtin): %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("built-in config copy should clear ai.json, stat err=%v", err)
	}

	// Environment override without an explicit env key has no key: never
	// silently reuses the built-in key.
	t.Setenv("TILEMCU_AI_ENDPOINT", "https://env.example/v1/chat/completions")
	cfg, src = LoadAIConfigWithSource()
	if src != "env" || cfg.APIKey != "" {
		t.Fatalf("env override should not inherit built-in key: source=%q", src)
	}
}

func TestAppSaveAISettingsIsolation(t *testing.T) {
	isolateTileMCUConfig(t)
	builtin := builtinAIConfig()
	a := &App{}
	a.reloadAIConfig()
	if a.aiSource != "builtin" {
		t.Fatalf("new app source = %q, want builtin", a.aiSource)
	}

	// Saving an empty draft while already on built-in keeps built-in active.
	a.aiDraft = AIConfig{}
	a.saveAISettings()
	if a.aiError != "" || a.aiSource != "builtin" {
		t.Fatalf("empty save on builtin failed: err=%q source=%q", a.aiError, a.aiSource)
	}

	a.aiDraft = AIConfig{
		Endpoint: "https://custom.example/v1/chat/completions",
		Model:    "my-model",
		APIKey:   "my-own-user-key",
	}
	a.saveAISettings()
	if a.aiError != "" || a.aiSource != "user" || a.aiCfg.APIKey != "my-own-user-key" {
		t.Fatalf("custom save failed: err=%q source=%q", a.aiError, a.aiSource)
	}
	if a.aiDraft.APIKey != "my-own-user-key" {
		t.Fatalf("draft should keep the user's own key for redisplay (password field)")
	}
	for _, text := range []string{a.status, a.pendingToast} {
		if (strings.Contains(text, "my-own-user-key") || (builtin.APIKey != "" && strings.Contains(text, builtin.APIKey))) {
			t.Fatalf("status/toast leaked an API key")
		}
	}

	// Clearing all fields removes the override and returns to built-in.
	a.aiDraft = AIConfig{}
	a.saveAISettings()
	if a.aiError != "" || a.aiSource != "builtin" || !aiConfigSame(a.aiCfg, builtin) {
		t.Fatalf("clear should restore built-in: err=%q source=%q", a.aiError, a.aiSource)
	}
	if a.aiDraft.APIKey != "" || a.aiDraft.Endpoint != "" || a.aiDraft.Model != "" {
		t.Fatalf("draft should be empty after restoring built-in")
	}
	for _, text := range []string{a.status, a.pendingToast} {
		if builtin.APIKey != "" && strings.Contains(text, builtin.APIKey) {
			t.Fatalf("status/toast leaked the built-in key")
		}
	}
}

func containsString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

