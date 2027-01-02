package app

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestSyncM61ATHTTPTemplateAssets writes the Ai-M61 AT HTTP template graph
// into assets/lazy/project_templates.json for the browser build. Run with
// TILEMCU_SYNC_M61_TEMPLATE=1, then refresh the catalog via
// TestSyncProjectTemplateCatalogChunk.
func TestSyncM61ATHTTPTemplateAssets(t *testing.T) {
	if os.Getenv("TILEMCU_SYNC_M61_TEMPLATE") != "1" {
		t.Skip("set TILEMCU_SYNC_M61_TEMPLATE=1 to write Ai-M61 AT HTTP template graph")
	}
	path := "assets/lazy/project_templates.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	payload := map[string]string{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	for _, spec := range m61ATHTTPDemoSpecs() {
		p := buildM61ATHTTPProject(spec)
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("marshal %s: %v", spec.ID, err)
		}
		payload[spec.ID] = string(data)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		t.Fatalf("encode payload: %v", err)
	}
	if err := os.WriteFile(path, bytes.TrimSpace(buf.Bytes()), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestM61ATHTTPTemplateExport(t *testing.T) {
	specs := m61ATHTTPDemoSpecs()
	if len(specs) == 0 {
		t.Fatal("missing M61 AT HTTP template spec")
	}
	spec := specs[0]
	p := buildM61ATHTTPProject(spec)
	if p == nil {
		t.Fatal("buildM61ATHTTPProject returned nil")
	}
	if p.Settings.TargetPlatform != "mounriver" {
		t.Errorf("target platform=%q, want mounriver", p.Settings.TargetPlatform)
	}
	foundBlocks := map[string]bool{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			foundBlocks[b.Type] = true
		}
	}
	for _, wantTyp := range []string{"uart.init", "at.command", "at.http_request", "at.http_poll", "flow.loop"} {
		if !foundBlocks[wantTyp] {
			t.Errorf("template missing block type %q", wantTyp)
		}
	}

	// The template must be registered in the template gallery metadata.
	foundMeta := false
	for _, meta := range ListProjectTemplates() {
		if meta.ID == spec.ID {
			foundMeta = true
			break
		}
	}
	if !foundMeta {
		t.Errorf("template %q not registered in ListProjectTemplates()", spec.ID)
	}

	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	mainC := files["Core/Src/main.c"]
	if mainC == "" {
		t.Fatal("missing Core/Src/main.c")
	}
	for _, want := range []string{
		`AT+WAUTOCONN=1`,
		`AT+WCONFIG=2`,
		`bsp_at_http_request("UART1", "waterbox.mybug.cn", 80, "/get_control.php", 5000)`,
		`bsp_at_http_poll("UART1", http_resp, (int)sizeof(http_resp))`,
		`/post_data.php?temp=25.0&tds=300&turb=12&ph=7.2&status=1`,
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("main.c missing %q\n%s", want, mainC)
		}
	}
	blocksH := files["Core/Inc/blocks.h"]
	for _, want := range []string{
		"int bsp_at_http_request(const char *instance, const char *host, int port, const char *path, int timeout_ms);",
		"int bsp_at_http_poll(const char *instance, char *resp, int resp_len);",
		"char http_resp[512];",
	} {
		if !strings.Contains(blocksH, want) {
			t.Errorf("blocks.h missing %q", want)
		}
	}
	bsp := files["Core/Src/bsp_arch.c"]
	for _, want := range []string{
		"int bsp_at_http_request(const char *instance, const char *host, int port, const char *path, int timeout_ms)",
		"AT+HTTPCLIENTLINE=1,2,application/x-www-form-urlencoded,",
		"int bsp_at_http_poll(const char *instance, char *resp, int resp_len)",
		`strcmp(g_bsp_at_http.line, "OK") == 0`,
		`strncmp(g_bsp_at_http.line, "ERROR", 5) == 0`,
		"char line[512];",
		"char body[512];",
		"if (g_bsp_at_http.active) return 0;",
	} {
		if !strings.Contains(bsp, want) {
			t.Errorf("bsp_arch.c missing AT HTTP runtime %q", want)
		}
	}

	// A project without AT HTTP blocks must not carry the helper's Flash/RAM.
	plain := NewProject("plain_ch32v", "CH32V303CBT6")
	plain.Settings.TargetPlatform = "mounriver"
	pr := plain.Main()
	ui := plain.AddBlock(pr, "uart.init", 0, 0)
	ui.Params["instance"] = "UART1"
	ui.Params["tx"] = "PA9"
	ui.Params["rx"] = "PA10"
	plainBSP := targetFileMap(GenerateProjectForTarget(plain))["Core/Src/bsp_arch.c"]
	if strings.Contains(plainBSP, "bsp_at_http_request") || strings.Contains(plainBSP, "g_bsp_at_http") {
		t.Errorf("plain CH32V export should prune unused AT HTTP runtime")
	}

	// Host simulation target also needs linkable stubs for non-MCU preview.
	hostGP := GenerateProject(p)
	hostFiles := targetFileMap(hostGP)
	if !strings.Contains(hostFiles["Core/Src/tile_platform.c"], "int tile_at_http_request(") {
		t.Errorf("host tile_platform.c missing tile_at_http_request runtime")
	}
	dirHost, byPathHost := writeGeneratedFiles(t, hostGP)
	compileGeneratedWithGCC(t, dirHost, byPathHost, false)

	if _, err := os.Stat(riscvTestCompilerPath()); err == nil {
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gp)
		_, errs, _ := compileRiscvExportedProject(p, dir)
		if len(errs) > 0 {
			t.Fatalf("M61 AT HTTP template real RISC-V compile/link failed:\n%s", strings.Join(errs, "\n"))
		}
	}
}
