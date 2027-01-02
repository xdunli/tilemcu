//go:build !js || import_worker

package app

import (
	"encoding/xml"
	"path"
	"regexp"
	"strings"
)

// KeilConfig is the subset of a Keil MDK-ARM .uvprojx project configuration
// that maps onto TileMCU's unified ProjectSettings model.
type KeilConfig struct {
	Found        bool
	File         string
	TargetName   string
	Device       string
	Vendor       string
	Cpu          string
	Toolchain    string
	ToolsetName  string
	CStandard    string
	OptLevel     string
	Defines      []string
	IncludePaths []string
	ScatterFile  string
	StartupFile  string
	Libraries    []string
	SourceFiles  []string
	RawPCCUsed   string
}

// ParseKeilProjectConfig scans imported files for a .uvprojx/.uvproj project and
// extracts compiler options (macro definitions, include paths, optimization,
// C standard, toolchain version, scatter file) from its first target.
// originalKeilProjectFile returns the preserved original Keil project file
// path (if any), preferring top-level project files.
func originalKeilProjectFile(files map[string]string) string {
	best := ""
	bestScore := -1 << 30
	for rel, text := range files {
		low := strings.ToLower(rel)
		if !(strings.HasSuffix(low, ".uvprojx") || strings.HasSuffix(low, ".uvproj")) || strings.TrimSpace(text) == "" {
			continue
		}
		score := -strings.Count(low, "/") * 2
		if strings.Count(low, "/") == 0 {
			score += 20
		}
		if strings.HasSuffix(low, ".uvproj") {
			score += 5 // classic .uvproj is typical for C51/C251 projects
		}
		if score > bestScore || (score == bestScore && rel < best) {
			bestScore = score
			best = rel
		}
	}
	return best
}

func ParseKeilProjectConfig(files map[string]string, projectHints ...string) KeilConfig {
	paths := make([]string, 0, len(files))
	for rel, text := range files {
		low := strings.ToLower(rel)
		if (strings.HasSuffix(low, ".uvprojx") || strings.HasSuffix(low, ".uvproj")) && strings.TrimSpace(text) != "" {
			paths = append(paths, rel)
		}
	}
	if len(paths) == 0 {
		return KeilConfig{}
	}
	// Prefer top-level / project-named uvprojx files, then deterministic order.
	best := paths[0]
	bestScore := -1 << 30
	for _, rel := range paths {
		low := strings.ToLower(rel)
		score := 0
		if strings.Count(low, "/") == 0 {
			score += 20
		}
		if strings.Contains(low, "mdk") {
			score += 2
		}
		if strings.HasSuffix(low, ".uvprojx") {
			score += 5
		}
		score -= strings.Count(low, "/")
		if score > bestScore || (score == bestScore && rel < best) {
			bestScore = score
			best = rel
		}
	}
	cfg := parseKeilUVProjx(files[best], files, best, projectHints...)
	if cfg.Found {
		cfg.File = best
	}
	return cfg
}

type keilTargetState struct {
	cfg      KeilConfig
	seen     map[string]bool
	excluded map[string]bool
	lastFile string
}

func parseKeilUVProjx(text string, files map[string]string, relFile string, projectHints ...string) KeilConfig {
	text = strings.TrimPrefix(text, "\ufeff")
	dec := xml.NewDecoder(strings.NewReader(text))
	stack := []string{}
	bufs := []*strings.Builder{{}}
	states := []*keilTargetState{}
	baseDir := path.Dir(relFile)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			bufs = append(bufs, &strings.Builder{})
			if strings.HasSuffix(strings.ToLower(strings.Join(stack, "/")), "/targets/target") {
				states = append(states, &keilTargetState{seen: map[string]bool{}, excluded: map[string]bool{}})
			}
		case xml.CharData:
			bufs[len(bufs)-1].Write(t)
		case xml.EndElement:
			p := strings.Join(stack, "/")
			val := strings.TrimSpace(bufs[len(bufs)-1].String())
			if len(bufs) > 1 {
				bufs = bufs[:len(bufs)-1]
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			lowPath := strings.ToLower(p)
			if len(states) > 0 && strings.Contains(lowPath, "/targets/target/") {
				st := states[len(states)-1]
				cfg := &st.cfg
				hasSuffix := func(s string) bool { return strings.HasSuffix(p, s) }
				mark := func(k string) bool {
					if st.seen[k] {
						return false
					}
					st.seen[k] = true
					return true
				}
				switch {
				case hasSuffix("/Target/TargetName"):
					cfg.TargetName = val
				case hasSuffix("/Target/ToolsetName"):
					if cfg.ToolsetName == "" {
						cfg.ToolsetName = val
					}
				case hasSuffix("/TargetCommonOption/Device"):
					if cfg.Device == "" {
						cfg.Device = val
					}
				case hasSuffix("/TargetCommonOption/Vendor"):
					if cfg.Vendor == "" {
						cfg.Vendor = val
					}
				case hasSuffix("/TargetCommonOption/Cpu"):
					if cfg.Cpu == "" {
						cfg.Cpu = val
					}
				case hasSuffix("/TargetCommonOption/StartupFile"):
					if cfg.StartupFile == "" && val != "" {
						cfg.StartupFile = val
					}
				case hasSuffix("/Target/pCCUsed"):
					if cfg.RawPCCUsed == "" {
						cfg.RawPCCUsed = val
					}
				case hasSuffix("/Cads/Optim"):
					if mark("optim") {
						cfg.OptLevel = keilOptimToFlag(val)
					}
				case hasSuffix("/Cads/uC99"):
					if mark("uc99") {
						if val == "1" {
							cfg.CStandard = "c99"
						} else {
							cfg.CStandard = "c11"
						}
					}
				case hasSuffix("/Cads/VariousControls/Define") || hasSuffix("/Carm/VariousControls/Define") || hasSuffix("/C51/VariousControls/Define") || hasSuffix("/Ax51/VariousControls/Define"):
					if !st.seen["define"] && strings.TrimSpace(val) != "" {
						cfg.Defines = splitKeilList(val)
						st.seen["define"] = true
					}
				case hasSuffix("/Cads/VariousControls/IncludePath") || hasSuffix("/Carm/VariousControls/IncludePath") || hasSuffix("/C51/VariousControls/IncludePath") || hasSuffix("/TargetCommonOption/IncludePath"):
					if !st.seen["include"] && strings.TrimSpace(val) != "" {
						cfg.IncludePaths = splitKeilIncludePaths(val, baseDir)
						if len(cfg.IncludePaths) > 0 {
							st.seen["include"] = true
						}
					}
				case hasSuffix("/LDads/ScatterFile"):
					if mark("scatter") {
						cfg.ScatterFile = val
					}
				case hasSuffix("/File/FilePath"):
					if val != "" {
						cfg.SourceFiles = append(cfg.SourceFiles, val)
						st.lastFile = val
					}
				case hasSuffix("/FileOption/CommonProperty/IncludeInBuild"):
					// Keil groups often list alternative-board drivers but mark
					// them excluded from the build; honor that selection.
					if st.lastFile != "" && strings.TrimSpace(val) == "0" {
						st.excluded[st.lastFile] = true
					}
				}
				if strings.HasSuffix(lowPath, "/uac6") {
					st.seen["uac6set"] = true
					st.seen["uac6"] = val == "1"
				}
			}
		}
	}
	if len(states) == 0 {
		return KeilConfig{}
	}
	chosen := chooseKeilTarget(states, relFile, projectHints...)
	cfg := chosen.cfg
	seen := chosen.seen
	if len(chosen.excluded) > 0 && len(cfg.SourceFiles) > 0 {
		kept := make([]string, 0, len(cfg.SourceFiles))
		for _, f := range cfg.SourceFiles {
			if chosen.excluded[f] {
				continue
			}
			kept = append(kept, f)
		}
		cfg.SourceFiles = kept
	}
	if cfg.Device == "" && cfg.IncludePaths == nil && cfg.RawPCCUsed == "" {
		return KeilConfig{}
	}
	cfg.Found = true
	// Toolchain detection: prefer explicit toolset / uAC6, otherwise pCCUsed.
	upToolset := strings.ToUpper(cfg.ToolsetName)
	if strings.Contains(upToolset, "MCS-51") || strings.Contains(upToolset, "C51") || strings.Contains(upToolset, "C251") || strings.Contains(upToolset, "C351") {
		cfg.Toolchain = "c51"
	} else if seen["uac6set"] {
		if seen["uac6"] {
			cfg.Toolchain = "armcc6"
		} else {
			cfg.Toolchain = "armcc5"
		}
	} else {
		up := strings.ToUpper(cfg.RawPCCUsed)
		switch {
		case strings.Contains(up, "V6"), strings.Contains(up, "ARMCLANG"), strings.Contains(up, "CLANG"):
			cfg.Toolchain = "armcc6"
		case strings.Contains(up, "V5"), strings.Contains(up, "ARMCC"):
			cfg.Toolchain = "armcc5"
		default:
			cfg.Toolchain = "armcc6"
		}
	}
	if cfg.CStandard == "" {
		cfg.CStandard = "c11"
	}
	if cfg.OptLevel == "" {
		cfg.OptLevel = "-O0"
	}
	// Resolve scatter file and startup file relative to the uvprojx directory,
	// then to the imported project root.
	if cfg.ScatterFile != "" {
		cfg.ScatterFile = normalizeKeilPath(baseDir, cfg.ScatterFile, files)
	}
	if cfg.StartupFile != "" {
		cfg.StartupFile = normalizeKeilPath(baseDir, cfg.StartupFile, files)
	}
	// Normalize the selected target's source file list; these paths determine
	// which user sources are compiled instead of every .c file in the folder.
	if len(cfg.SourceFiles) > 0 {
		seenSrc := map[string]bool{}
		cleanSrc := make([]string, 0, len(cfg.SourceFiles))
		for _, f := range cfg.SourceFiles {
			p := normalizeKeilPath(baseDir, f, files)
			if p == "" || !strings.HasSuffix(strings.ToLower(p), ".c") || seenSrc[p] {
				continue
			}
			seenSrc[p] = true
			cleanSrc = append(cleanSrc, p)
		}
		cfg.SourceFiles = cleanSrc
	}
	// Infer firmware library hint from defines.
	hasHAL, hasSPL := false, false
	for _, d := range cfg.Defines {
		up := strings.ToUpper(d)
		if strings.HasPrefix(up, "USE_HAL_DRIVER") {
			hasHAL = true
		}
		if strings.HasPrefix(up, "USE_STDPERIPH_DRIVER") || strings.HasPrefix(up, "USE_STD_PERIPH_DRIVER") {
			hasSPL = true
		}
	}
	if hasHAL {
		cfg.Libraries = append(cfg.Libraries, "hal")
	}
	if hasSPL {
		cfg.Libraries = append(cfg.Libraries, "spl")
	}
	cfg.Libraries = cleanStringList(append(cfg.Libraries, "cmsis"))
	return cfg
}

// chooseKeilTarget picks the target matching the imported project folder or
// uvprojx name. Multi-target Keil packs (e.g. the Ai-Thinker BU01 SDK) list
// several evaluation-board targets first and put the real application target
// later; blindly taking the first target imports the wrong MCU.
func chooseKeilTarget(states []*keilTargetState, relFile string, projectHints ...string) *keilTargetState {
	if len(states) == 1 {
		return states[0]
	}
	norm := func(s string) string {
		var b strings.Builder
		for _, r := range strings.ToLower(strings.TrimSpace(s)) {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	hints := []string{}
	addHint := func(s string) {
		if n := norm(s); n != "" {
			hints = append(hints, n)
		}
	}
	for _, h := range projectHints {
		addHint(h)
	}
	dir := path.Dir(relFile)
	base := strings.TrimSuffix(path.Base(relFile), path.Ext(relFile))
	addHint(base)
	for i := 0; i < 3 && dir != "." && dir != "/" && dir != ""; i++ {
		addHint(path.Base(dir))
		dir = path.Dir(dir)
	}
	for _, h := range hints {
		for _, st := range states {
			if norm(st.cfg.TargetName) == h {
				return st
			}
		}
	}
	return states[0]
}

func splitKeilList(val string) []string {
	fields := strings.FieldsFunc(val, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	})
	return cleanStringList(fields)
}

func keilOptimToFlag(val string) string {
	switch strings.TrimSpace(val) {
	case "2":
		return "-O1"
	case "3":
		return "-O2"
	case "4":
		return "-O3"
	case "6":
		return "-Os"
	case "7":
		return "-Oz"
	default:
		return "-O0"
	}
}

func splitKeilIncludePaths(val, baseDir string) []string {
	parts := strings.FieldsFunc(val, func(r rune) bool {
		return r == ';' || r == '\n' || r == '\r'
	})
	out := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		p = strings.ReplaceAll(p, "\\", "/")
		if strings.HasPrefix(p, "..") {
			p = path.Clean(path.Join(baseDir, p))
		} else {
			p = path.Clean(p)
		}
		p = strings.TrimPrefix(p, "./")
		if p != "" && p != "." {
			out = append(out, p)
		}
	}
	return cleanStringList(out)
}

func normalizeKeilPath(baseDir, raw string, files map[string]string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\"'()") {
		// Keil startup entries can embed descriptions such as
		// `"LIB\STARTUP.A51" ("Standard 8051 Startup Code")`; these are not
		// project-relative source paths.
		return ""
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(raw, "$$") || (len(raw) > 1 && raw[1] == ':') {
		// Device-driver / absolute references cannot be mapped into the project.
		return ""
	}
	cand := path.Clean(path.Join(baseDir, raw))
	if _, ok := files[cand]; ok {
		return cand
	}
	clean := strings.TrimPrefix(raw, "./")
	if _, ok := files[clean]; ok {
		return clean
	}
	// Not imported yet (usually a shared Libraries/Utilities folder next to
	// the project root): keep the project-relative resolved path so callers can
	// locate and capture the dependency.
	if cand != "." && !strings.HasPrefix(cand, "../") {
		return cand
	}
	return cand
}

// KeilDeviceToChip maps a Keil <Device> model (usually without package suffix)
// back to a supported TileMCU chip.
func KeilDeviceToChip(device string) *ChipSpec {
	d := strings.ToUpper(strings.TrimSpace(device))
	if d == "" {
		return nil
	}
	normDevice := strings.ToLower(normalizeChipToken(device))
	// STC AI8051U is sold under the STC8051U catalog name; some Keil device
	// databases use "STC8051U-8Bit Series" with trailing series/package text.
	if strings.Contains(normDevice, "ai8051u") || strings.Contains(normDevice, "stc8051u") {
		if c := lookupChip("STC8051U"); c != nil {
			return c
		}
	}
	if c := ChipByName(d); c != nil {
		return c
	}
	if normDevice == "" {
		return nil
	}
	ensureChipCatalogReady()
	bestName := ""
	bestLen := -1
	consider := func(name string) *ChipSpec {
		n := strings.ToLower(normalizeChipToken(name))
		if n == "" {
			return nil
		}
		if n == normDevice {
			return lookupChip(name)
		}
		if strings.Contains(normDevice, n) || (len(normDevice) >= 5 && strings.Contains(n, normDevice)) {
			if len(n) > bestLen || (len(n) == bestLen && (bestName == "" || name < bestName)) {
				bestLen = len(n)
				bestName = name
			}
		}
		return nil
	}
	for _, c := range chipDB {
		if hit := consider(c.Name); hit != nil {
			return hit
		}
	}
	for _, e := range catalogEntries {
		if hit := consider(e.Name); hit != nil {
			return hit
		}
	}
	if bestName != "" {
		return lookupChip(bestName)
	}
	best := (*ChipSpec)(nil)
	for _, c := range chipDB {
		n := strings.ToUpper(c.Name)
		if strings.HasPrefix(n, d) && len(n)-len(d) <= 4 {
			if best == nil || len(c.Name) < len(best.Name) {
				best = c
			}
		}
	}
	if best != nil {
		return best
	}
	fallbackName := ""
	for i := range catalogEntries {
		n := strings.ToUpper(catalogEntries[i].Name)
		if !strings.HasPrefix(n, d) || len(n)-len(d) > 4 {
			continue
		}
		if fallbackName == "" || len(n) < len(fallbackName) || (len(n) == len(fallbackName) && n < fallbackName) {
			fallbackName = catalogEntries[i].Name
		}
	}
	if fallbackName != "" {
		return lookupChip(fallbackName)
	}
	return nil
}

// CMakeConfig holds compile settings recovered from an imported CMake project.
type CMakeConfig struct {
	Found        bool
	File         string
	Toolchain    string
	CStandard    string
	OptLevel     string
	Defines      []string
	IncludePaths []string
	LinkerScript string
	ChipHint     string
}

var (
	reCMakeProject  = regexp.MustCompile(`(?i)\bproject\s*\(\s*([A-Za-z0-9_\-\.]+)`)
	reCMakeCStd     = regexp.MustCompile(`(?i)set\s*\(\s*CMAKE_C_STANDARD\s+(\d+)`)
	reCMakeCStd20   = regexp.MustCompile(`(?i)-std=(c99|gnu99|c11|gnu11|c17|gnu17)\b`)
	reCMakeOpt      = regexp.MustCompile(`(?i)(?:^|\s)(-O[0-3s])(?:\s|$)`)
	reCMakeMCpu     = regexp.MustCompile(`(?i)-mcpu=([a-z0-9_\-]+)`)
	reCMakeDef      = regexp.MustCompile(`(?i)(?:add_definitions|add_compile_definitions|target_compile_definitions)\s*\(([^)]*)\)`)
	reCMakeDefTok   = regexp.MustCompile(`(?:^|\s)-D([A-Za-z_][A-Za-z0-9_]*(?:=[^\s")]*)?)`)
	reCMakeIncDir   = regexp.MustCompile(`(?i)(?:include_directories|target_include_directories)\s*\(([^)]*)\)`)
	reCMakeIncPath  = regexp.MustCompile(`(?i)set\s*\(\s*([A-Za-z0-9_\-]+)\s+["']?([^"'\s)]+)["']?\s*\)`)
	reCMakeLinker   = regexp.MustCompile(`(?i)(?:-T|--script=)\s*["']?([^\s"')]+)`)
	reCMakeChip     = regexp.MustCompile(`(?i)\b((?:STM32|GD32|ESP32|STC32|STC8|ASR6|TL32)[A-Z0-9][A-Z0-9_\-]{2,20})\b`)
	reCMakeCompiler = regexp.MustCompile(`(?i)(arm-none-eabi-gcc|armclang|armcc|gnu)\b`)
)

// ParseCMakeProjectConfig extracts include paths, defines, standard, optimization
// and hinted toolchain/chip from imported CMakeLists.txt files.
func ParseCMakeProjectConfig(files map[string]string) CMakeConfig {
	paths := []string{}
	for rel, text := range files {
		if strings.EqualFold(path.Base(rel), "CMakeLists.txt") && strings.TrimSpace(text) != "" {
			paths = append(paths, rel)
		}
	}
	if len(paths) == 0 {
		return CMakeConfig{}
	}
	// Prefer the shallowest CMakeLists.txt.
	best := paths[0]
	for _, p := range paths[1:] {
		if strings.Count(p, "/") < strings.Count(best, "/") || (strings.Count(p, "/") == strings.Count(best, "/") && p < best) {
			best = p
		}
	}
	joined := strings.Builder{}
	baseDir := path.Dir(best)
	// Combine all CMakeLists + *.cmake files so target-level settings are seen.
	for rel, txt := range files {
		low := strings.ToLower(rel)
		if strings.EqualFold(path.Base(rel), "CMakeLists.txt") || strings.HasSuffix(low, ".cmake") {
			joined.WriteString(txt)
			joined.WriteString("\n")
		}
	}
	all := joined.String()
	cfg := CMakeConfig{Found: true, File: best, Toolchain: "gnu", CStandard: "c11", OptLevel: "-O0"}
	if m := reCMakeCStd.FindStringSubmatch(all); len(m) > 1 {
		switch m[1] {
		case "99":
			cfg.CStandard = "c99"
		case "11", "17":
			cfg.CStandard = "c11"
		}
	}
	if m := reCMakeCStd20.FindStringSubmatch(all); len(m) > 1 {
		if strings.Contains(strings.ToLower(m[1]), "99") {
			cfg.CStandard = "c99"
		} else if strings.Contains(strings.ToLower(m[1]), "gnu") {
			cfg.CStandard = "gnu11"
		} else {
			cfg.CStandard = "c11"
		}
	}
	if m := reCMakeOpt.FindStringSubmatch(all); len(m) > 1 {
		cfg.OptLevel = normalizeChoice(m[1], validOptLevels, "-O0")
	}
	defSet := map[string]bool{}
	addDef := func(v string) {
		v = strings.TrimSpace(strings.Trim(v, `"'`))
		v = strings.TrimPrefix(v, "-D")
		if v == "" || strings.ContainsAny(v, "${}()") || defSet[v] {
			return
		}
		defSet[v] = true
		cfg.Defines = append(cfg.Defines, v)
	}
	for _, m := range reCMakeDef.FindAllStringSubmatch(all, -1) {
		body := m[1]
		for _, tok := range strings.Fields(body) {
			up := strings.ToUpper(tok)
			if up == "PRIVATE" || up == "PUBLIC" || up == "INTERFACE" || up == "DEBUG" || up == "RELEASE" {
				continue
			}
			if strings.HasPrefix(tok, "-D") {
				addDef(tok)
			} else if !strings.Contains(tok, "(") && !strings.HasPrefix(tok, "$") && reDefName.MatchString(tok) {
				// target_compile_definitions accepts bare macro names.
				addDef(tok)
			}
		}
	}
	reVar := map[string]string{}
	for _, m := range reCMakeIncPath.FindAllStringSubmatch(all, -1) {
		if len(m) > 2 {
			reVar[m[1]] = strings.TrimSuffix(m[2], "/")
		}
	}
	resolveCMakePath := func(p string) string {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"'`)
		if p == "" || strings.Contains(p, "${") && !strings.Contains(p, "CMAKE_CURRENT_SOURCE_DIR") {
			return ""
		}
		p = strings.ReplaceAll(p, "${CMAKE_CURRENT_SOURCE_DIR}", ".")
		p = strings.ReplaceAll(p, "${PROJECT_SOURCE_DIR}", ".")
		p = strings.ReplaceAll(p, "${CMAKE_SOURCE_DIR}", ".")
		for k, v := range reVar {
			p = strings.ReplaceAll(p, "${"+k+"}", v)
		}
		if strings.Contains(p, "${") || strings.Contains(p, "$<") {
			return ""
		}
		p = strings.ReplaceAll(p, "\\", "/")
		if strings.HasPrefix(p, "/") || (len(p) > 1 && p[1] == ':') {
			return "" // absolute host paths are not portable
		}
		p = path.Clean(path.Join(baseDir, p))
		p = strings.TrimPrefix(p, "./")
		if p == "." || p == "" {
			return ""
		}
		return p
	}
	incSet := map[string]bool{}
	for _, m := range reCMakeIncDir.FindAllStringSubmatch(all, -1) {
		for _, tok := range strings.Fields(m[1]) {
			up := strings.ToUpper(tok)
			if up == "PRIVATE" || up == "PUBLIC" || up == "INTERFACE" {
				continue
			}
			if p := resolveCMakePath(tok); p != "" && !incSet[p] {
				incSet[p] = true
				cfg.IncludePaths = append(cfg.IncludePaths, p)
			}
		}
	}
	if m := reCMakeLinker.FindStringSubmatch(all); len(m) > 1 {
		if resolved := resolveCMakePath(m[1]); resolved != "" {
			cfg.LinkerScript = resolved
		} else {
			cfg.LinkerScript = normalizeKeilPath(baseDir, m[1], files)
		}
	}
	if m := reCMakeMCpu.FindStringSubmatch(all); len(m) > 1 {
		low := strings.ToLower(m[1])
		switch {
		case strings.Contains(low, "cortex-m0plus"):
			cfg.ChipHint = "cortex-m0plus"
		case strings.Contains(low, "cortex-m0"):
			cfg.ChipHint = "cortex-m0"
		case strings.Contains(low, "cortex-m4"):
			cfg.ChipHint = "cortex-m4"
		case strings.Contains(low, "cortex-m7"):
			cfg.ChipHint = "cortex-m7"
		case strings.Contains(low, "cortex-m3"):
			cfg.ChipHint = "cortex-m3"
		}
	}
	if m := reCMakeChip.FindStringSubmatch(all); len(m) > 1 {
		if strings.EqualFold(m[1], "GNU") {
			// regexp matched a compiler keyword, not a chip.
		} else {
			cfg.ChipHint = m[1]
		}
	}
	if m := reCMakeCompiler.FindStringSubmatch(all); len(m) > 1 {
		low := strings.ToLower(m[1])
		if strings.Contains(low, "armclang") || strings.Contains(low, "armcc") {
			cfg.Toolchain = "armcc6"
		} else {
			cfg.Toolchain = "gnu"
		}
	}
	cfg.Defines = cleanStringList(cfg.Defines)
	cfg.IncludePaths = cleanStringList(cfg.IncludePaths)
	return cfg
}

var reDefName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(=[A-Za-z0-9_\+\-\.]+)?$`)

// ApplyKeilConfigToProject writes parsed Keil settings into p.Settings.
func ApplyKeilConfigToProject(p *Project, cfg KeilConfig) {
	if p == nil || !cfg.Found {
		return
	}
	def := DefaultProjectSettings(p.Chip)
	s := def
	s.TargetPlatform = "keil"
	if cfg.Toolchain != "" {
		s.Toolchain = cfg.Toolchain
	}
	if cfg.CStandard != "" {
		s.CStandard = cfg.CStandard
	}
	if cfg.OptLevel != "" {
		s.OptLevel = cfg.OptLevel
	}
	s.Defines = cleanStringList(append([]string{"TILEMCU_GENERATED"}, cfg.Defines...))
	s.IncludePaths = cleanStringList(append(append([]string{}, cfg.IncludePaths...), "Core/Inc", "drivers"))
	if cfg.ScatterFile != "" {
		s.LinkerScript = cfg.ScatterFile
	}
	if cfg.StartupFile != "" {
		s.StartupFile = cfg.StartupFile
	}
	if len(cfg.Libraries) > 0 {
		s.Libraries = cleanStringList(cfg.Libraries)
	}
	if len(cfg.SourceFiles) > 0 {
		s.SelectedSources = cleanStringList(cfg.SourceFiles)
	}
	p.Settings = s
	p.NormalizeSettings()
}

// ApplyCMakeConfigToProject writes parsed CMake settings into p.Settings.
func ApplyCMakeConfigToProject(p *Project, cfg CMakeConfig) {
	if p == nil || !cfg.Found {
		return
	}
	s := DefaultProjectSettings(p.Chip)
	s.TargetPlatform = "cmake"
	if cfg.Toolchain != "" {
		s.Toolchain = cfg.Toolchain
	}
	if cfg.CStandard != "" {
		s.CStandard = cfg.CStandard
	}
	if cfg.OptLevel != "" {
		s.OptLevel = cfg.OptLevel
	}
	s.Defines = cleanStringList(append([]string{"TILEMCU_GENERATED"}, cfg.Defines...))
	s.IncludePaths = cleanStringList(append(append([]string{}, cfg.IncludePaths...), "Core/Inc", "drivers"))
	if cfg.LinkerScript != "" {
		s.LinkerScript = cfg.LinkerScript
	}
	p.Settings = s
	p.NormalizeSettings()
}
