package main

import (
	"strings"
	"testing"
)

func TestCortexMStartupStackExpandedForEnoughRAM(t *testing.T) {
	large := platformLayout{Device: "STM32F103C8", RAMKB: 20}
	if got := keilStartupSource(large); !strings.Contains(got, "Stack_Size      EQU     0x00000800") {
		t.Fatalf("20KB-RAM Keil startup did not get 2KB stack:\n%s", got[:min(len(got), 240)])
	}
	if got := gnuLinkerScript(large); !strings.Contains(got, "_Min_Stack_Size = 0x800;") {
		t.Fatalf("20KB-RAM GNU linker script did not reserve 2KB stack:\n%s", got[:min(len(got), 240)])
	}
	small := platformLayout{Device: "STM32F103C6", RAMKB: 10}
	if got := keilStartupSource(small); !strings.Contains(got, "Stack_Size      EQU     0x00000400") {
		t.Fatalf("10KB-RAM Keil startup should keep 1KB stack")
	}
	if got := gnuLinkerScript(small); !strings.Contains(got, "_Min_Stack_Size = 0x400;") {
		t.Fatalf("10KB-RAM GNU linker script should keep 1KB stack")
	}
}

func TestTuneSDKStartupStack(t *testing.T) {
	arm := "; ST startup\nStack_Size      EQU     0x00000400\nStack_Mem SPACE Stack_Size\n"
	got := tuneCortexMStartupStack(arm, 20)
	if !strings.Contains(got, "Stack_Size      EQU     0x00000800") {
		t.Fatalf("ARM startup stack not raised: %q", got)
	}
	if tuned := tuneCortexMStartupStack(arm, 6); tuned != arm {
		t.Fatalf("low-RAM startup should be untouched: %q", tuned)
	}
	ld := "_Min_Heap_Size = 0x200;\n_Min_Stack_Size = 0x400; /* required */\n"
	if got := tuneGNULinkerStack(ld, 20); !strings.Contains(got, "_Min_Stack_Size = 0x800;") {
		t.Fatalf("GNU linker stack not raised: %q", got)
	}
	if got := tuneGNULinkerStack(ld, 6); got != ld {
		t.Fatalf("low-RAM linker should be untouched: %q", got)
	}
}

func TestGeneratedKeilProjectRaisesStartupStack(t *testing.T) {
	p := NewProject("stack-test", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	gp := GenerateProjectForTarget(p)
	found := false
	for _, f := range gp.Files {
		if f.Path == "Core/Startup/startup_armasm.s" || strings.HasPrefix(f.Path, "Core/Startup/arm/") {
			if !strings.HasSuffix(strings.ToLower(f.Path), ".s") {
				continue
			}
			found = true
			if !strings.Contains(f.Content, "0x00000800") {
				t.Errorf("startup %s does not use a 2KB stack:\n%s", f.Path, f.Content[:min(len(f.Content), 200)])
			}
			if strings.Contains(f.Content, "Stack_Size      EQU     0x00000400") {
				t.Errorf("startup %s still uses the old 1KB stack", f.Path)
			}
		}
	}
	if !found {
		t.Fatal("no Keil ARM startup file generated")
	}
}

func TestOLEDAndI2CBuffersAreNotOnStack(t *testing.T) {
	p := NewProject("stack-oled", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	show1 := p.AddBlock(main, "oled.show", 0, 0)
	show1.Params["text"] = "Temp: %d C"
	show1.Params["args"] = "temp"
	show1.Params["font"] = "16x16"
	show1.Params["mode"] = "文本"
	show2 := p.AddBlock(main, "oled.show", 0, 0)
	show2.Params["text"] = "Hum: %d %%"
	show2.Params["args"] = "hum"
	show2.Params["font"] = "16x16"
	show2.Params["mode"] = "文本"
	p.AddEdge(main, initB.ID, "out", show1.ID, "in")
	p.AddEdge(main, show1.ID, "out", show2.ID, "in")

	gp := GenerateProjectForTarget(p)
	code := generatedFileContent(gp, "Core/Src/main.c") + "\n" + generatedFileContent(gp, "Core/Src/blocks.c")
	if strings.Count(code, "static char fmt_buf[128];") < 2 {
		t.Fatalf("OLED format buffers should be static:\n%s", code)
	}
	if strings.Contains(code, "\n    char fmt_buf[128];") {
		t.Fatalf("OLED format buffer is still stack-allocated:\n%s", code)
	}
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	if !strings.Contains(bsp, "static uint8_t buf[129];") {
		t.Fatal("bsp_i2c_write_bytes buffer should be static")
	}
	if strings.Contains(bsp, "\n        uint8_t buf[129];") {
		t.Fatal("bsp_i2c_write_bytes buffer is still stack-allocated")
	}
}
