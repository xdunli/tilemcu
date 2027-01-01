//go:build !js || import_worker

package main

import (
	"strings"
	"testing"
)

func TestImportInoSketchRoundtrip(t *testing.T) {
	src := `#include <ESP8266WiFi.h>
#include <WiFiClient.h>

const char* SSID = "MyWiFi";
#define BAUD 9600
int counter = 0;

void setup() {
  Serial.begin(BAUD);
  WiFi.begin(SSID, "pass");
}

void loop() {
  counter = counter + 1;
  delay(1000);
}

void helper(int x) {
  counter = counter + x;
}
`
	proj, report, err := ImportSourceFileFromMemory("demo.ino", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if report == nil || !strings.Contains(report.Mode, "Arduino") {
		t.Fatalf("unexpected import report: %+v", report)
	}
	if !projectIsESP8266Chip(proj) {
		t.Fatalf("chip = %s, want ESP8266", proj.Chip)
	}
	if proj.Settings.TargetPlatform != "arduino" {
		t.Fatalf("target = %s, want arduino", proj.Settings.TargetPlatform)
	}
	if !strings.Contains(proj.BusinessCode, "const char* SSID") || !strings.Contains(proj.BusinessCode, "#define BAUD") {
		t.Fatalf("file-scope config lost: %q", proj.BusinessCode)
	}
	main := proj.Main()
	var hasSetup, hasLoop, hasHelper, hasInclude bool
	for _, b := range main.Blocks {
		if b.Type == "cfg.include" && b.Params["header"] == "<ESP8266WiFi.h>" {
			hasInclude = true
		}
		if b.Type == "esp8266.wifi_connect" && b.Params["ssid"] == "MyWiFi" {
			hasSetup = true
		}
		if b.Type == "flow.loop" && strings.Contains(b.Params["condition"], "1") {
			hasLoop = true
		}
		if b.Type == "code.function" && strings.Contains(b.Params["signature"], "helper") {
			hasHelper = true
		}
	}
	if !hasInclude || !hasSetup || !hasLoop || !hasHelper {
		t.Fatalf("missing blocks: include=%v setup=%v loop=%v helper=%v", hasInclude, hasSetup, hasLoop, hasHelper)
	}
	gen := GenerateProjectForTarget(proj)
	byName := map[string]string{}
	for _, f := range gen.Files {
		byName[pathBase(f.Path)] = f.Content
	}
	if mainSrc := byName["main.cpp"] + byName["main.c"]; !strings.Contains(mainSrc, "tile_esp8266_wifi_connect") || !strings.Contains(mainSrc, "counter = counter + 1;") {
		t.Fatalf("exported main lost setup/loop logic:\n%s", mainSrc)
	}
	if helperSrc := byName["blocks.cpp"] + byName["blocks.c"]; !strings.Contains(helperSrc, "void helper(int x)") {
		t.Fatalf("exported blocks lost helper function:\n%s", helperSrc)
	}
	if cfg := byName["bsp_app_config.h"]; !strings.Contains(cfg, "SSID") || !strings.Contains(cfg, "#define BAUD") {
		t.Fatalf("exported config lost globals/macros:\n%s", cfg)
	}
}

func TestImportInoVisualBlockMapping(t *testing.T) {
	src := `#include <ESP8266WiFi.h>
const char* SSID = "MyWiFi";
int ledPin = 2;
void setup() {
  Serial.begin(115200);
  pinMode(ledPin, OUTPUT);
  digitalWrite(ledPin, HIGH);
  WiFi.begin(SSID, "pass");
  delay(200);
}
void loop() {
  digitalWrite(ledPin, LOW);
  delay(1000);
}
`
	proj, report, err := ImportSourceFileFromMemory("led.ino", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, b := range proj.Main().Blocks {
		counts[b.Type]++
	}
	for _, want := range []string{"cfg.include", "uart.init", "gpio.init", "gpio.write", "esp8266.wifi_connect", "flow.delay", "flow.loop"} {
		if counts[want] == 0 {
			t.Fatalf("missing visual block %s; got %v", want, counts)
		}
	}
	if counts["gpio.write"] < 2 || counts["flow.delay"] < 2 {
		t.Fatalf("expected mapped gpio.write/delay in setup and loop; got %v", counts)
	}
	if report.PatternBlocks < 7 {
		t.Fatalf("expected >=7 recognized visual statements, got %d", report.PatternBlocks)
	}
	gen := GenerateProjectForTarget(proj)
	byName := map[string]string{}
	for _, f := range gen.Files {
		byName[pathBase(f.Path)] = f.Content
	}
	if cfg := byName["bsp_app_config.h"]; !strings.Contains(cfg, "#include <ESP8266WiFi.h>") ||
		!strings.Contains(cfg, "SSID") || !strings.Contains(cfg, "ledPin") {
		t.Fatalf("exported config lost includes/constants:\n%s", cfg)
	}
	if mainSrc := byName["main.cpp"] + byName["main.c"]; !strings.Contains(mainSrc, "tile_esp8266_wifi_connect") ||
		!strings.Contains(mainSrc, "bsp_delay_ms") {
		t.Fatalf("exported main lost mapped calls:\n%s", mainSrc)
	}
}

func TestImportInoHTTPClientSequence(t *testing.T) {
	src := `#include <ESP8266WiFi.h>
#include <ESP8266HTTPClient.h>
#include <WiFiClient.h>
const char* API = "http://api.example.com/data";
int ledPin = 2;
void setup() {
  pinMode(ledPin, OUTPUT);
  WiFiClient client;
  HTTPClient http;
  http.begin(client, API);
  int code = http.GET();
  if (code == 200) {
    digitalWrite(ledPin, LOW);
  }
  http.end();
}
void loop() { delay(1000); }
`
	proj, _, err := ImportSourceFileFromMemory("http.ino", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, b := range proj.Main().Blocks {
		if b.Type == "esp8266.http_request" && b.Params["url"] == "http://api.example.com/data" &&
			b.Params["status_var"] == "code" {
			found = true
		}
	}
	if !found {
		t.Fatalf("HTTPClient sequence with status_var not mapped to esp8266.http_request")
	}
	var hasIf bool
	for _, b := range proj.Main().Blocks {
		if b.Type == "flow.if" && strings.Contains(b.Params["condition"], "code == 200") {
			hasIf = true
		}
	}
	if !hasIf {
		t.Fatalf("intermediate if (code == 200) was lost")
	}
	gen := GenerateProjectForTarget(proj)
	for _, f := range gen.Files {
		if pathBase(f.Path) == "main.cpp" || pathBase(f.Path) == "main.c" {
			if !strings.Contains(f.Content, "tile_esp8266_http_request") ||
				!strings.Contains(f.Content, "int code = tile_esp8266_http_last_status();") ||
				!strings.Contains(f.Content, "if (code == 200)") {
				t.Fatalf("exported main lost HTTP/status semantics:\n%s", f.Content)
			}
		}
	}
}

func TestImportInoSketchDoesNotAffectC(t *testing.T) {
	src := `int main(void) { return 0; }
`
	proj, report, err := ImportSourceFileFromMemory("plain.c", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if report == nil || strings.Contains(report.Mode, "Arduino") {
		t.Fatalf("plain C file should use normal import, got %+v", report)
	}
	if projectIsESP8266Chip(proj) {
		t.Fatalf("plain C file should not be retargeted to ESP8266")
	}
}
