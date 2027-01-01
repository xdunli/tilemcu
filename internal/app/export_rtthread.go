//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path"
	"strings"
)

const rtThreadSConscript = `import os
from building import *

cwd = GetCurrentDir()
src = Glob(os.path.join(cwd, 'Core/Src', '*.c'))
cpp_path = [
    os.path.join(cwd, 'Core/Inc'),
    os.path.join(cwd, 'drivers'),
]
group = DefineGroup('tilemcu', src, depend=[''], CPPPATH=cpp_path)

Return('group')
`

func rtThreadReadme(p *Project) string {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = "TileMCU"
	}
	chip := strings.TrimSpace(p.Chip)
	return fmt.Sprintf(lazyChunkString(lazyAssetKindCodegenExtras, "rtThreadReadmeTemplate"), name, dash(chip))
}

// findMatchingBrace returns the index of the closing brace matching the opening
// brace at openIdx, skipping comments and string/char literals.
func rtFindMatchingBrace(src string, openIdx int) int {
	depth := 0
	inString := false
	inChar := false
	inLineComment := false
	inBlockComment := false
	for i := openIdx; i < len(src); i++ {
		c := src[i]
		if inLineComment {
			if c == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if inString {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		if inChar {
			if c == '\\' {
				i++
				continue
			}
			if c == '\'' {
				inChar = false
			}
			continue
		}
		switch c {
		case '/':
			if i+1 < len(src) && src[i+1] == '/' {
				inLineComment = true
				i++
				continue
			}
			if i+1 < len(src) && src[i+1] == '*' {
				inBlockComment = true
				i++
				continue
			}
		case '"':
			inString = true
		case '\'':
			inChar = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func stripCStatements(body string, statements ...string) string {
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		skip := false
		for _, stmt := range statements {
			if trim == stmt {
				skip = true
				break
			}
		}
		if skip {
			out = append(out, "    /* RT-Thread BSP 负责板级初始化，已跳过: "+trim+" */")
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// adaptMainForRTThread converts the generated int main(void) {...} (if found)
// into a void RT-Thread thread entry and appends the thread creation boilerplate.
func adaptMainForRTThread(src string) (string, bool) {
	// Locate "int main(...)" at line start (allow whitespace before int).
	lines := strings.Split(src, "\n")
	mainLine := -1
	openOffset := -1
	searchFrom := 0
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if mainLine < 0 && (strings.HasPrefix(trim, "int main(") || strings.HasPrefix(trim, "int main (")) {
			mainLine = i
			for j := 0; j < len(lines); j++ {
				if j < i {
					searchFrom += len(lines[j]) + 1
				}
			}
			rel := strings.Index(line, "{")
			if rel >= 0 {
				openOffset = searchFrom + rel
			} else {
				// Opening brace on a following line.
				pos := searchFrom + len(line) + 1
				for k := i + 1; k < len(lines); k++ {
					if rel = strings.Index(lines[k], "{"); rel >= 0 {
						openOffset = pos + rel
						break
					}
					pos += len(lines[k]) + 1
				}
			}
			break
		}
	}
	if mainLine < 0 || openOffset < 0 {
		return src, false
	}
	closeOffset := rtFindMatchingBrace(src, openOffset)
	if closeOffset < 0 {
		return src, false
	}
	body := src[openOffset+1 : closeOffset]
	body = stripCStatements(body, "HAL_Init();", "SystemClock_Config();")
	// A void thread entry cannot "return 0;". Rewrite every bare return inside
	// the main body (including early returns in branches), not just the last one.
	body = rewriteReturnStatements(body, "return 0;", "return;")
	threadFunc := "static void tilemcu_thread_entry(void *parameter)\n{\n    (void)parameter;\n" + body + "\n}\n"
	// Replace the original main declaration and body while preserving code after it.
	lineStart := mainLineOffset(src, mainLine)
	prefix := src[:lineStart]
	suffix := src[closeOffset+1:]
	header := "#include <rtthread.h>\n"
	if !strings.Contains(prefix, "#include <rtthread.h>") {
		if idx := strings.Index(prefix, "#include"); idx >= 0 {
			prefix = prefix[:idx] + header + prefix[idx:]
		} else {
			prefix = header + prefix
		}
	}
	boilerplate := `
#ifndef TILEMCU_THREAD_STACK_SIZE
#define TILEMCU_THREAD_STACK_SIZE 2048
#endif
#ifndef TILEMCU_THREAD_PRIORITY
#define TILEMCU_THREAD_PRIORITY 20
#endif
#ifndef TILEMCU_THREAD_TIMESLICE
#define TILEMCU_THREAD_TIMESLICE 10
#endif

static int tilemcu_app_init(void)
{
    rt_thread_t tid = rt_thread_create("tilemcu", tilemcu_thread_entry, RT_NULL,
                                       TILEMCU_THREAD_STACK_SIZE, TILEMCU_THREAD_PRIORITY,
                                       TILEMCU_THREAD_TIMESLICE);
    if (tid == RT_NULL) return -RT_ERROR;
    rt_thread_startup(tid);
    return RT_EOK;
}
INIT_APP_EXPORT(tilemcu_app_init);
`
	return prefix + threadFunc + suffix + boilerplate, true
}

func mainLineOffset(src string, lineIdx int) int {
	off := 0
	for i := 0; i < lineIdx; i++ {
		n := strings.IndexByte(src[off:], '\n')
		if n < 0 {
			return len(src)
		}
		off += n + 1
	}
	return off
}

func rtThreadWantedGeneratedPath(p string) bool {
	p = strings.ReplaceAll(p, "\\", "/")
	base := path.Base(p)
	switch {
	case strings.HasPrefix(p, "Core/Inc/") && strings.HasSuffix(p, ".h"):
		return true
	case strings.HasPrefix(p, "Core/Src/") && strings.HasSuffix(p, ".c"):
		if p == "Core/Src/main.c" || p == "Core/Src/syscalls_gcc.c" || p == "Core/Src/tilemcu_cmsis_gcc.c" {
			return false
		}
		if strings.HasPrefix(base, "system_") {
			return false
		}
		return true
	case strings.HasPrefix(p, "drivers/") && strings.HasSuffix(p, ".h"):
		// Keep generated module driver headers at drivers/*.h; skip vendor
		// CMSIS/HAL trees which are provided by the RT-Thread BSP.
		rest := strings.TrimPrefix(p, "drivers/")
		return !strings.Contains(rest, "/")
	default:
		return false
	}
}

// buildRTThreadExportFiles creates an RT-Thread BSP integration package under
// prefix + "rt-thread/".
func buildRTThreadExportFiles(p *Project, prefix string) ([]ExportExtraFile, []string) {
	if p == nil {
		return nil, []string{"没有工程，无法生成 RT-Thread 适配工程"}
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	work.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(work)
	var files []ExportExtraFile
	var warnings []string
	mainSrc := ""
	for _, gf := range gen.Files {
		rel := strings.ReplaceAll(gf.Path, "\\", "/")
		if rel == "Core/Src/main.c" {
			mainSrc = gf.Content
			continue
		}
		if !rtThreadWantedGeneratedPath(rel) {
			continue
		}
		files = append(files, ExportExtraFile{
			Path: prefix + "rt-thread/tilemcu/" + rel,
			Data: []byte(gf.Content),
		})
	}
	appSrc := ""
	if mainSrc != "" {
		if adapted, ok := adaptMainForRTThread(mainSrc); ok {
			appSrc = adapted
		} else {
			warnings = append(warnings, "RT-Thread 适配：未能定位生成工程 main 函数，已写入最小线程入口")
		}
	} else {
		warnings = append(warnings, "RT-Thread 适配：未找到生成工程 main.c，已写入最小线程入口")
	}
	if appSrc == "" {
		appSrc = `#include <rtthread.h>
#include "bsp_hal.h"

static void tilemcu_thread_entry(void *parameter)
{
    (void)parameter;
    bsp_platform_init();
    while (1) {
        rt_thread_mdelay(1000);
    }
}

#ifndef TILEMCU_THREAD_STACK_SIZE
#define TILEMCU_THREAD_STACK_SIZE 2048
#endif
#ifndef TILEMCU_THREAD_PRIORITY
#define TILEMCU_THREAD_PRIORITY 20
#endif
#ifndef TILEMCU_THREAD_TIMESLICE
#define TILEMCU_THREAD_TIMESLICE 10
#endif

static int tilemcu_app_init(void)
{
    rt_thread_t tid = rt_thread_create("tilemcu", tilemcu_thread_entry, RT_NULL,
                                       TILEMCU_THREAD_STACK_SIZE, TILEMCU_THREAD_PRIORITY,
                                       TILEMCU_THREAD_TIMESLICE);
    if (tid == RT_NULL) return -RT_ERROR;
    rt_thread_startup(tid);
    return RT_EOK;
}
INIT_APP_EXPORT(tilemcu_app_init);
`
	}
	files = append(files,
		ExportExtraFile{Path: prefix + "rt-thread/applications/tilemcu_app.c", Data: []byte(appSrc)},
		ExportExtraFile{Path: prefix + "rt-thread/tilemcu/SConscript", Data: []byte(rtThreadSConscript)},
		ExportExtraFile{Path: prefix + "rt-thread/README.md", Data: []byte(rtThreadReadme(p))},
	)
	return files, warnings
}
