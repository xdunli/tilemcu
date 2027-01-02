package app

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func assertValidXML(t *testing.T, rel, content string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(content))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Errorf("invalid XML in %s: %v", rel, err)
			return
		}
	}
}

func assertValidJSON(t *testing.T, rel, content string) {
	t.Helper()
	// Strip // comments if present in VS Code jsonc files.
	lines := strings.Split(content, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), "//") {
			continue
		}
		cleaned = append(cleaned, ln)
	}
	raw := []byte(strings.Join(cleaned, "\n"))
	if !json.Valid(raw) {
		var tmp any
		err := json.Unmarshal(raw, &tmp)
		t.Errorf("invalid JSON in %s: %v", rel, err)
	}
}

func buildRichAuditProject(name, chip string) *Project {
	p := NewProject(name, chip)
	m := p.Main()
	u := p.AddBlock(m, "uart.init", 0, 0)
	u.Params["instance"] = "USART1"
	u.Params["baud"] = "115200"
	g := p.AddBlock(m, "gpio.init", 0, 0)
	g.Params["pin"] = "PA5"
	g.Params["mode"] = "推挽输出"
	gw := p.AddBlock(m, "gpio.write", 0, 0)
	gw.Params["pin"] = "PA5"
	gw.Params["level"] = "高"
	d := p.AddBlock(m, "flow.delay", 0, 0)
	d.Params["ms"] = "200"
	p.AddEdge(m, u.ID, "out", g.ID, "in")
	p.AddEdge(m, g.ID, "out", gw.ID, "in")
	p.AddEdge(m, gw.ID, "out", d.ID, "in")
	return p
}

var (
	reKeilFilePath    = regexp.MustCompile(`<FilePath>([^<]+)</FilePath>`)
	reKeilScatterPath = regexp.MustCompile(`<ScatterFile>([^<]+)</ScatterFile>`)
	reIARProjDirPath  = regexp.MustCompile(`\$PROJ_DIR\$\\([^<"]+)`)
	reSESFileName     = regexp.MustCompile(`file_name="([^"]+)"`)
	reMakeCMakeRef    = regexp.MustCompile(`\b((?:Core|Drivers|SDK|drivers)/[A-Za-z0-9_./-]+\.(?:c|s|S|ld|sct|icf))\b`)
	reUnresolvedTok   = regexp.MustCompile(`\b(__P__|__NAME__|__CHIP__|__TILEMCU_[A-Z0-9_]+__)\b`)
)

// TestExportedProjectsIntegrityAllTargets verifies that every exported target
// produces well-formed XML/JSON project files, zero dangling source/startup/linker
// references, zero duplicate output paths, and zero unresolved template tokens.
func TestExportedProjectsIntegrityAllTargets(t *testing.T) {
	cases := []struct {
		name    string
		chip    string
		targets []string
	}{
		{
			name:    "stm32f1_audit",
			chip:    "STM32F103C8T6",
			targets: []string{"keil", "cmake", "makefile", "iar", "cubeide", "platformio", "vscode", "ses", "eclipse", "source"},
		},
		{
			name:    "stm32f4_audit",
			chip:    "STM32F407VGT6",
			targets: []string{"keil", "cmake", "makefile", "iar", "cubeide"},
		},
		{
			name:    "ch32v_audit",
			chip:    "CH32V307VCT6",
			targets: []string{"mounriver", "cmake", "makefile", "source"},
		},
		{
			name:    "gd32_audit",
			chip:    "GD32F103C8T6",
			targets: []string{"keil", "cmake", "makefile", "iar", "source"},
		},
		{
			name:    "esp32_audit",
			chip:    "ESP32",
			targets: []string{"cmake", "platformio", "source"},
		},
		{
			name:    "esp8266_audit",
			chip:    "ESP8266",
			targets: []string{"arduino", "platformio", "source"},
		},
		{
			name:    "stc89_audit",
			chip:    "STC89C52RC",
			targets: []string{"keil", "makefile", "source"},
		},
	}

	for _, tc := range cases {
		for _, target := range tc.targets {
			t.Run(tc.name+"/"+target, func(t *testing.T) {
				p := buildRichAuditProject(tc.name, tc.chip)
				p.Settings.TargetPlatform = target
				if reason := exportTargetUnavailableReason(p, target); reason != "" {
					t.Skipf("target %s unavailable for %s: %s", target, tc.chip, reason)
				}
				gen := GenerateProjectForTarget(p)
				if len(gen.Files) == 0 {
					t.Fatalf("empty export for %s/%s (warnings=%v)", tc.chip, target, gen.Warnings)
				}

				fileSet := map[string]string{}
				for _, f := range gen.Files {
					clean := path.Clean(strings.ReplaceAll(f.Path, "\\", "/"))
					if _, dup := fileSet[clean]; dup {
						t.Errorf("duplicate exported file path: %s", clean)
					}
					fileSet[clean] = f.Content

					low := strings.ToLower(clean)
					// Check XML / JSON well-formedness.
					switch {
					case strings.HasSuffix(low, ".uvprojx"), strings.HasSuffix(low, ".uvoptx"),
						strings.HasSuffix(low, ".ewp"), strings.HasSuffix(low, ".project"),
						strings.HasSuffix(low, ".cproject"), strings.HasSuffix(low, ".emproject"),
						strings.HasSuffix(low, ".cproj"), strings.HasSuffix(low, ".wvproj"):
						assertValidXML(t, clean, f.Content)
					case strings.HasSuffix(low, ".json"):
						assertValidJSON(t, clean, f.Content)
					}

					// Check for unresolved template placeholders in generated code/build files.
					if !strings.HasSuffix(low, ".md") && !strings.HasSuffix(low, ".txt") {
						if m := reUnresolvedTok.FindString(f.Content); m != "" {
							t.Errorf("unresolved template placeholder %q in %s", m, clean)
						}
					}
				}

				// Verify Keil .uvprojx references actually exist in exported files.
				for rel, content := range fileSet {
					low := strings.ToLower(rel)
					baseDir := path.Dir(rel)
					if strings.HasSuffix(low, ".uvprojx") {
						for _, m := range reKeilFilePath.FindAllStringSubmatch(content, -1) {
							ref := strings.ReplaceAll(strings.TrimSpace(m[1]), "\\", "/")
							if ref == "" || strings.HasPrefix(ref, "$") {
								continue
							}
							resolved := path.Clean(path.Join(baseDir, ref))
							if _, ok := fileSet[resolved]; !ok {
								t.Errorf("%s references missing file %q (resolved %q)", rel, ref, resolved)
							}
						}
						for _, m := range reKeilScatterPath.FindAllStringSubmatch(content, -1) {
							ref := strings.ReplaceAll(strings.TrimSpace(m[1]), "\\", "/")
							if ref == "" {
								continue
							}
							resolved := path.Clean(path.Join(baseDir, ref))
							if _, ok := fileSet[resolved]; !ok {
								t.Errorf("%s references missing scatter file %q (resolved %q)", rel, ref, resolved)
							}
						}
					}
					if strings.HasSuffix(low, ".ewp") {
						for _, m := range reIARProjDirPath.FindAllStringSubmatch(content, -1) {
							ref := strings.ReplaceAll(strings.TrimSpace(m[1]), "\\", "/")
							if ref == "" || strings.HasSuffix(ref, "/") || !strings.Contains(path.Base(ref), ".") {
								continue // include directory, not file
							}
							resolved := path.Clean(path.Join(baseDir, ref))
							if _, ok := fileSet[resolved]; !ok {
								t.Errorf("%s references missing file %q (resolved %q)", rel, ref, resolved)
							}
						}
					}
					if strings.HasSuffix(low, ".emproject") {
						for _, m := range reSESFileName.FindAllStringSubmatch(content, -1) {
							ref := strings.ReplaceAll(strings.TrimSpace(m[1]), "\\", "/")
							if ref == "" || strings.Contains(ref, "$(") {
								continue
							}
							resolved := path.Clean(path.Join(baseDir, ref))
							if _, ok := fileSet[resolved]; !ok {
								t.Errorf("%s references missing file %q (resolved %q)", rel, ref, resolved)
							}
						}
					}
					if rel == "Makefile" || rel == "CMakeLists.txt" {
						for _, m := range reMakeCMakeRef.FindAllStringSubmatch(content, -1) {
							ref := path.Clean(m[1])
							if _, ok := fileSet[ref]; !ok {
								t.Errorf("%s references missing file %q", rel, ref)
							}
						}
					}
				}

				// For RealSDK STM32 exports, verify THIRD_PARTY_NOTICES.md exists.
				if gen.RealSDK && strings.HasPrefix(tc.chip, "STM32") {
					if _, ok := fileSet["THIRD_PARTY_NOTICES.md"]; !ok {
						t.Errorf("RealSDK export missing THIRD_PARTY_NOTICES.md")
					}
				}
			})
		}
	}
}

// TestExportedTemplatesCompileWithHostGCC exports a broad cross-section of
// built-in project templates (basic, sensor, OLED, LoRa, PID, motor, wireless)
// and compiles the generated portable C sources with real host GCC (-std=c11)
// to verify zero syntax errors, missing headers, or undeclared symbols.
func TestExportedTemplatesCompileWithHostGCC(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not available on PATH")
	}

	templates := ListProjectTemplates()
	if len(templates) == 0 {
		t.Fatal("no project templates loaded")
	}

	// When TILEMCU_AUDIT_ALL_TEMPLATES=1, compile EVERY portable template in the
	// entire 800+ template library; otherwise sample 48 diverse templates.
	auditAll := strings.TrimSpace(os.Getenv("TILEMCU_AUDIT_ALL_TEMPLATES")) == "1"
	seenCat := map[string]int{}
	picked := []ProjectTemplate{}
	for _, tpl := range templates {
		if !auditAll && seenCat[tpl.Category] >= 6 {
			continue
		}
		p := tpl.Build()
		if p == nil {
			continue
		}
		// Skip ESP-IDF / C51-only templates that don't use portable tile_hal.h host sim.
		up := strings.ToUpper(p.Chip)
		if strings.HasPrefix(up, "STC") || strings.HasPrefix(up, "AT89") || strings.HasPrefix(up, "ESP") {
			continue
		}
		seenCat[tpl.Category]++
		picked = append(picked, tpl)
		if !auditAll && len(picked) >= 48 {
			break
		}
	}
	t.Logf("auditing %d templates with host GCC (auditAll=%v)", len(picked), auditAll)

	for _, tpl := range picked {
		t.Run(tpl.ID, func(t *testing.T) {
			p := tpl.Build()
			p.Settings.TargetPlatform = "source"
			gen := GenerateProject(p)
			if len(gen.Files) == 0 {
				t.Fatalf("empty generated project for template %s", tpl.ID)
			}
			dir := t.TempDir()
			cFiles := []string{}
			hasTileHal := false
			for _, f := range gen.Files {
				full := filepath.Join(dir, filepath.FromSlash(f.Path))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
					t.Fatal(err)
				}
				if f.Path == "Core/Inc/tile_hal.h" {
					hasTileHal = true
				}
				if strings.HasPrefix(f.Path, "Core/Src/") && strings.HasSuffix(strings.ToLower(f.Path), ".c") {
					cFiles = append(cFiles, full)
				}
			}
			if !hasTileHal || len(cFiles) == 0 {
				t.Skipf("template %s does not emit portable tile_hal.h C sources", tpl.ID)
			}
			args := []string{
				"-std=c11", "-Wall", "-fsyntax-only",
				"-I" + filepath.Join(dir, "Core", "Inc"),
				"-I" + filepath.Join(dir, "drivers"),
				"-I" + dir,
			}
			args = append(args, cFiles...)
			cmd := exec.Command(gcc, args...)
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out
			if err := cmd.Run(); err != nil {
				t.Fatalf("template %s (%s, chip=%s) failed host GCC compile:\n%s", tpl.ID, tpl.Name, p.Chip, out.String())
			}
		})
	}
}
