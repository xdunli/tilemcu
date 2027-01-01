//go:build !js

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestESP8266ArduinoExportFixesPortIncludeAndBusinessCodeInline(t *testing.T) {
	tpl := TemplateByID("esp8266-native-wifi-sta")
	if tpl == nil {
		t.Fatal("missing esp8266-native-wifi-sta")
	}
	p := tpl.Build()
	p.BusinessCode = `struct EspBridgeCtx {
    bool started = false;
    int stmLen = 0;
};
void esp_parse_line(const char *line) {
    const char *js = strchr(line, ':');
    int local_count = 2;
    (void)js;
    (void)local_count;
}
int top_counter = 3;
const char *top_label = "ok";
/* int commented = 1; */
/*
int in_block_comment = 2;
*/
const char *brace_text = "{ not a block }";
unsigned long top_ticks = 0;
#define ESP_TEST_MACRO(x) \
    int macro_local = (x);
int top_after_macro = 1;
`
	gen := GenerateProjectForTarget(p)
	byName := map[string]string{}
	for _, f := range gen.Files {
		byName[strings.ToLower(pathBase(f.Path))] = f.Content
	}
	portHeader, hasPortHeader := byName["bsp_esp8266_port.h"]
	if !hasPortHeader || !strings.Contains(portHeader, "tile_esp8266_wifi_connect") {
		t.Fatalf("flattened sketch missing bsp_esp8266_port.h with tile_esp8266_* declarations")
	}
	blocksH := byName["blocks.h"]
	if strings.Contains(blocksH, `#include "tile_esp8266_port.h"`) {
		t.Fatalf("blocks.h still includes the non-existent tile_esp8266_port.h:\n%s", blocksH)
	}
	if !strings.Contains(blocksH, `#include "bsp_esp8266_port.h"`) {
		t.Fatalf("blocks.h does not include bsp_esp8266_port.h:\n%s", blocksH)
	}
	cfg := byName["bsp_app_config.h"]
	for _, want := range []string{
		"inline void esp_parse_line(const char *line) {",
		"inline int top_counter = 3;",
		"inline const char *top_label = \"ok\";",
		"inline const char *brace_text = \"{ not a block }\";",
		"inline unsigned long top_ticks = 0;",
		"inline int top_after_macro = 1;",
	} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("bsp_app_config.h missing top-level inline variable %q:\n%s", want, cfg)
		}
	}
	for _, bad := range []string{
		"inline inline ", "inline bool started",
		"inline int stmLen", "inline const char *js",
		"inline int local_count", "inline int commented",
		"inline int in_block_comment", "inline int macro_local",
	} {
		if strings.Contains(cfg, bad) {
			t.Fatalf("bsp_app_config.h wrongly inlined nested/non-global code %q:\n%s", bad, cfg)
		}
	}
}

func TestInlineESP8266BusinessGlobalsScopes(t *testing.T) {
	in := `/* leading { comment */
int a = 1;
String device_name = "esp";
WiFiClient http_client;
WiFiServer server(80);
inline void already_inline(void) {}
void setup_like(void) { int inside = 0; }
/* multi-line
   struct Fake { int x = 1; };
*/
void f(void)
{
    int local = 2;
    const char *s = "{"; // }
}
struct S {
    bool field = false;
};
`
	got := inlineESP8266BusinessGlobals(in)
	for _, want := range []string{
		"inline int a = 1;",
		"inline String device_name = \"esp\";",
		"inline WiFiClient http_client;",
		"inline WiFiServer server(80);",
		"inline void setup_like(void) { int inside = 0; }",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "inline inline ") {
		t.Fatalf("double inline injected:\n%s", got)
	}
	for _, bad := range []string{"inline int local", "inline const char *s", "inline bool field", "inline int x = 1"} {
		if strings.Contains(got, bad) {
			t.Fatalf("unexpected inline for %q:\n%s", bad, got)
		}
	}
}

func findArduinoCLI() string {
	if p := strings.TrimSpace(os.Getenv("TILEMCU_ARDUINO_CLI")); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath("arduino-cli"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		candidates := []string{
			`C:\Program Files\Arduino IDE\resources\app\lib\backend\resources\arduino-cli.exe`,
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "arduino-cli", "arduino-cli.exe"),
		}
		for _, p := range candidates {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

// TestESP8266ArduinoExportRealCompile is an end-to-end guard: it exports an
// ESP8266 native sketch (including businessCode with struct fields, function
// locals, top-level functions, globals and Arduino objects) and compiles it
// with the real esp8266:esp8266 Arduino core when arduino-cli is available.
func TestESP8266ArduinoExportRealCompile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Arduino compile in short mode")
	}
	cli := findArduinoCLI()
	if cli == "" {
		t.Skip("arduino-cli not found; set TILEMCU_ARDUINO_CLI to enable")
	}
	coreList, err := exec.Command(cli, "core", "list").CombinedOutput()
	if err != nil || !strings.Contains(string(coreList), "esp8266:esp8266") {
		t.Skipf("esp8266:esp8266 Arduino core not installed (err=%v)", err)
	}
	tpl := TemplateByID("esp8266-native-wifi-sta")
	if tpl == nil {
		t.Fatal("missing esp8266-native-wifi-sta")
	}
	p := tpl.Build()
	p.BusinessCode = `#include <ESP8266WiFi.h>
struct EspBridgeCtx {
    bool started = false;
    int stmLen = 0;
};
WiFiClient bridgeClient;
WiFiServer bridgeServer(8080);
String deviceLabel = "esp";
void esp_parse_line(const char *line) {
    const char *js = strchr(line, ':');
    int local_count = 2;
    (void)js;
    (void)local_count;
}
int top_counter = 3;
const char *top_label = "ok";
`
	gen := GenerateProjectForTarget(p)
	dir := t.TempDir()
	sketchDir := ""
	for _, f := range gen.Files {
		if strings.TrimSpace(f.Path) == "" {
			continue
		}
		outPath := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(outPath, []byte(f.Content), 0644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(strings.ToLower(f.Path), ".ino") {
			sketchDir = filepath.Dir(outPath)
		}
	}
	if sketchDir == "" {
		t.Fatalf("export did not produce an .ino sketch; files=%d", len(gen.Files))
	}
	buildDir := filepath.Join(dir, "build")
	cmd := exec.Command(cli, "compile", "--fqbn", "esp8266:esp8266:nodemcuv2", "--build-path", buildDir, sketchDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("esp8266 Arduino compile failed: %v\n%s", err, tailText(string(out), 4000))
	}
	if !strings.Contains(string(out), "Code in flash") && !strings.Contains(string(out), "Sketch uses") {
		t.Fatalf("arduino-cli compile did not report firmware size output:\n%s", tailText(string(out), 2000))
	}
}

func tailText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[len(s)-max:]
}
