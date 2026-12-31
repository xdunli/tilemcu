package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDistributedTemplatesBuildAndGenerate(t *testing.T) {
	cases := []struct {
		id      string
		chip    string
		search  string
		checks  []string
		file    string
		minVars int
	}{
		{
			id: "dist-greenhouse-slave", chip: "STM32F103C8T6", search: "温室从机", minVars: 12, file: "Core/Src/tile_rf24.c",
			checks: []string{`"AHT20"`, `"光敏电阻"`, `"YL-69"`, `"YG1006"`, `tile_rf24_link_init(0, (int)(node_id)`, `tile_rf24_link_send((int)(node_id), 1`, `app_build_oled(node_id, temp_x10`, `"LINK OK"`, `"HOST LOST!"`},
		},
		{
			id: "dist-charging-slave", chip: "STM32F103C8T6", search: "充电间从机", minVars: 14, file: "Core/Src/tile_rf24.c",
			checks: []string{`"AHT20"`, `"MQ-2"`, `"对射式红外"`, `tile_rf24_link_init(0, (int)(node_id)`, `tile_rf24_link_send((int)(node_id), 2`, `app_charge_pack`, `now_ms < 180000`, `"MQ2 WARMUP"`, `"HOST LOST!"`},
		},
		{
			id: "dist-greenhouse-master", chip: "STM32F407VET6", search: "温室主机", minVars: 15, file: "Core/Src/tile_rf24.c",
			checks: []string{`"SHT20"`, `tile_rf24_link_init(1, 0`, `tile_rf24_link_poll()`, `master_init(1);`, `master_task_acquire(`, `master_task_ui()`, `master_task_voice()`, `master_task_storage()`, `master_task_uart()`, `CHARGING ROOM`, `mst_tft_init`, `mst_sd_append_csv`, `mst_voice_play`, `tile_uart_send("USART1", json)`},
		},
		{
			id: "dist-charging-master", chip: "STM32F407VET6", search: "充电间主机", minVars: 15, file: "Core/Src/tile_rf24.c",
			checks: []string{`"SHT20"`, `tile_rf24_link_init(1, 0`, `tile_rf24_link_poll()`, `master_init(2);`, `master_task_acquire(`, `master_task_ui()`, `master_task_voice()`, `master_task_storage()`, `master_task_uart()`, `300000UL`, `mst_sd_flush`, `tile_uart_send("USART1", json)`},
		},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			tpl := TemplateByID(c.id)
			if tpl == nil {
				t.Fatalf("%s template missing", c.id)
			}
			if tpl.Category != TemplateCategoryProjects {
				t.Fatalf("category = %q", tpl.Category)
			}
			if got := filterTemplatesByQuery(ListProjectTemplates(), c.search); len(got) == 0 {
				t.Fatalf("search %q did not find %s", c.search, c.id)
			}
			p := tpl.Build()
			if p == nil || p.Main() == nil {
				t.Fatal("template build returned nil")
			}
			if p.Chip != c.chip {
				t.Fatalf("chip = %q, want %q", p.Chip, c.chip)
			}
			if len(p.Variables) < c.minVars {
				t.Fatalf("variables = %d, want >= %d", len(p.Variables), c.minVars)
			}
			for _, issue := range ValidateProject(p) {
				if issue.Severity == "error" {
					t.Errorf("validation error: %s", issue.Message)
				}
			}
			gp := GenerateProject(p)
			var mainC string
			hasRuntime := false
			for _, f := range gp.Files {
				if f.Path == "Core/Src/main.c" {
					mainC = f.Content
				}
				if f.Path == c.file {
					hasRuntime = true
				}
			}
			if mainC == "" {
				t.Fatal("missing generated main.c")
			}
			if !hasRuntime {
				t.Fatalf("generated project missing runtime %s", c.file)
			}
			for _, want := range c.checks {
				if !strings.Contains(mainC, want) {
					t.Errorf("main.c missing %q", want)
				}
			}
			if findCompiler("gcc") != nil {
				if res := CompileProject(p, "gcc"); res == nil || !res.OK {
					t.Fatalf("host compile failed: %+v", res)
				}
			}
		})
	}
}

func TestDistributedSlaveRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	for _, id := range []string{"dist-greenhouse-slave", "dist-charging-slave"} {
		p := buildPresetTemplateProject(id)
		if p == nil {
			t.Fatalf("%s build failed", id)
		}
		p.Settings.TargetPlatform = "makefile"
		gen := GenerateProjectForTarget(p)
		if !gen.RealSDK {
			t.Fatalf("%s expected real SDK project, warnings=%v", id, gen.Warnings)
		}
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gen)
		env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
		cmd := exec.Command(makeTool, "-j4")
		cmd.Dir = dir
		cmd.Env = env
		if dump, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s real export build failed: %v\n%s", id, err, string(dump))
		}
	}
}

func TestDistributedMasterRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("dist-greenhouse-master")
	if p == nil {
		t.Fatal("dist-greenhouse-master build failed")
	}
	p.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(p)
	if !gen.RealSDK {
		t.Fatalf("expected real SDK project, warnings=%v", gen.Warnings)
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gen)
	env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd := exec.Command(makeTool, "-j4")
	cmd.Dir = dir
	cmd.Env = env
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("real export build failed: %v\n%s", err, string(dump))
	}
}

func TestDistributedProjectFileRoundTrip(t *testing.T) {
	for _, id := range []string{"dist-greenhouse-slave", "dist-charging-slave", "dist-greenhouse-master", "dist-charging-master"} {
		p := buildPresetTemplateProject(id)
		if p == nil {
			t.Fatalf("%s build failed", id)
		}
		data, err := EncodeProjectFile(p)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeProjectFile(data)
		if err != nil {
			t.Fatal(err)
		}
		if decoded == nil || decoded.Chip != p.Chip {
			t.Fatalf("%s round trip lost identity", id)
		}
		if decoded.TotalBlocks() != p.TotalBlocks() {
			t.Fatalf("%s round trip blocks = %d, want %d", id, decoded.TotalBlocks(), p.TotalBlocks())
		}
	}
}
