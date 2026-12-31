//go:build !js

package main

import (
	"strings"
	"testing"
)

func TestESP8266NativeBlocksAndTemplates(t *testing.T) {
	wantTypes := []string{
		"esp8266.wifi_connect", "esp8266.tcp_connect", "esp8266.tcp_send",
		"esp8266.udp_send", "esp8266.http_request", "esp8266.mqtt_publish",
	}
	defs := map[string]*BlockDef{}
	for _, d := range buildBlockDefs() {
		defs[d.Type] = d
	}
	for _, typ := range wantTypes {
		d := defs[typ]
		if d == nil {
			t.Fatalf("missing ESP8266 native block %s", typ)
		}
		if !strings.Contains(d.Name, "ESP8266 原生") || !strings.Contains(d.Description, "ESP8266 原生") {
			t.Fatalf("block %s does not declare ESP8266 native / Arduino WiFi: %s", typ, d.Name)
		}
		if !strings.Contains(d.CodeTemplate, "tile_esp8266_") {
			t.Fatalf("block %s code template does not call tile_esp8266_*: %s", typ, d.CodeTemplate)
		}
	}
	// AT layer and ESP-IDF layer must stay intact.
	for _, typ := range []string{"at.wifi_join", "at.tcp_connect", "at.tcp_send", "at.mqtt_publish", "at.command", "at.on_urc", "wifi.sta_connect", "http.request"} {
		if defs[typ] == nil {
			t.Fatalf("existing block %s disappeared", typ)
		}
	}
	if len(presetProjectTemplateMeta) < 815 {
		t.Fatalf("template count = %d, want >= 815 (808 existing + 5 ESP8266 native + BLDC)", len(presetProjectTemplateMeta))
	}
	for _, id := range []string{
		"esp8266-native-wifi-sta", "esp8266-native-tcp-report", "esp8266-native-udp-send",
		"esp8266-native-http-client", "esp8266-native-mqtt-publish",
	} {
		tpl := TemplateByID(id)
		if tpl == nil {
			t.Fatalf("missing template %s", id)
		}
		if tpl.Chip != esp8266NativeChip {
			t.Fatalf("template %s chip = %s, want %s", id, tpl.Chip, esp8266NativeChip)
		}
		p := tpl.Build()
		if p == nil || p.Chip != esp8266NativeChip {
			t.Fatalf("template %s build invalid", id)
		}
		if p.Settings.TargetPlatform != "arduino" {
			t.Fatalf("template %s target = %s, want arduino", id, p.Settings.TargetPlatform)
		}
		if reason := exportTargetUnavailableReason(p, "arduino"); reason != "" {
			t.Fatalf("template %s arduino export unavailable: %s", id, reason)
		}
	}
}

func TestESP8266ArduinoExportRealRuntime(t *testing.T) {
	tpl := TemplateByID("esp8266-native-http-client")
	if tpl == nil {
		t.Fatal("missing esp8266-native-http-client")
	}
	p := tpl.Build()
	gen := GenerateProjectForTarget(p)
	byName := map[string]string{}
	for _, f := range gen.Files {
		byName[strings.ToLower(pathBase(f.Path))] = f.Content
	}
	ino := byName["esp8266_native_http_client.ino"]
	if ino == "" || !strings.Contains(ino, "setup()") {
		t.Fatal("missing real Arduino setup() sketch")
	}
	runtime := byName["tilemcu_esp8266_runtime.cpp"] + byName["tilemcu_esp8266_runtime.h"]
	for _, needle := range []string{"WiFi.begin", "WiFiClient", "WiFiUDP", "HTTPClient", "0x30", "CONNECT"} {
		if !strings.Contains(runtime, needle) {
			t.Fatalf("ESP8266 runtime lacks %q", needle)
		}
	}
	mainSrc := byName["main.c"]
	if mainSrc == "" {
		mainSrc = byName["main.cpp"]
	}
	if !strings.Contains(mainSrc, "tile_esp8266_http_request(") {
		t.Fatalf("generated main lacks tile_esp8266_http_request call:\n%s", mainSrc)
	}
	for _, banned := range []string{"bsp_arch.c", "bsp_esp8266_port.c"} {
		if _, ok := byName[banned]; ok {
			t.Fatalf("ESP8266 sketch must not include %s", banned)
		}
	}
}

func pathBase(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

