//go:build !js || import_worker

package main

import (
	"strings"
)

// importInoSketch converts an Arduino .ino sketch into a TileMCU project with
// setup()/loop() mapped to the main routine, file-scope config/declarations
// preserved as businessCode + cfg.include blocks, and all other functions
// preserved verbatim as code.function blocks.
//
// Correctness takes priority over visual block coverage: any statement that
// cannot be safely represented is kept losslessly as native C/C++ code.
func importInoSketch(base, text, displayDir string, report *ImportReport) (*Project, error) {
	name := strings.TrimSuffix(base, extLower(base))
	chip := ChipByName("ESP8266EX")
	if chip == nil {
		chip = DetectChipFromText(text)
	}
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}

	funcs := ExtractCFunctions(text)
	setupIdx, loopIdx := -1, -1
	for i := range funcs {
		switch funcs[i].Name {
		case "setup":
			if setupIdx < 0 {
				setupIdx = i
			}
		case "loop":
			if loopIdx < 0 {
				loopIdx = i
			}
		}
	}
	isSketch := setupIdx >= 0 || loopIdx >= 0

	proj := NewProject(name, chip.Name)
	proj.ImportedFrom = displayDir
	proj.ImportedFiles = map[string]string{base: text}
	proj.Settings.TargetPlatform = "arduino"
	mainRoutine := proj.Main()
	mainRoutine.Imported = true
	mainRoutine.Blocks = []*Block{}
	mainRoutine.Edges = []Edge{}

	if report != nil {
		report.Mode = "Arduino .ino 导入"
		report.Chip = chip.Name
		report.Functions = len(funcs)
		if displayDir != "" {
			report.Folder = displayDir + "\\" + base
		} else {
			report.Folder = base
		}
		report.Notes = append(report.Notes, "Arduino .ino 导入：芯片 "+chip.Name+"，目标平台 Arduino IDE")
	}

	// File-scope content: everything outside function bodies.
	prefix, suffix := splitFileScopeAroundFuncs(text, funcs)
	scopeText := strings.TrimSpace(prefix + "\n" + suffix)
	// Preprocessor directives are always collected from the raw source outside
	// function bodies: the scope scanner may skip a directive when a function
	// body was scanned first.
	includes := collectTopLevelIncludes(text, funcs)
	_, config := splitIncludesAndConfig(scopeText)
	if config != "" {
		proj.BusinessCode = config
	}

	// cfg.include blocks carry Arduino/library headers into the generated
	// config header (C++ compilation unit on ESP8266).
	for _, header := range includes {
		b := &Block{
			ID:     proj.NextBlockID(),
			Type:   "cfg.include",
			Label:  "包含头文件 " + header,
			X:      40,
			Y:      0,
			Params: map[string]string{"header": header},
		}
		var prev *Block
		if len(mainRoutine.Blocks) > 0 {
			prev = mainRoutine.Blocks[len(mainRoutine.Blocks)-1]
		}
		mainRoutine.Blocks = append(mainRoutine.Blocks, b)
		if prev != nil {
			mainRoutine.Edges = append(mainRoutine.Edges, Edge{
				ID: "e" + itoa(len(mainRoutine.Edges)), From: prev.ID, FromPort: "out", To: b.ID, ToPort: "in",
			})
		}
	}

	chainTo := func(b *Block) {
		var prev *Block
		if len(mainRoutine.Blocks) > 0 {
			prev = mainRoutine.Blocks[len(mainRoutine.Blocks)-1]
		}
		mainRoutine.Blocks = append(mainRoutine.Blocks, b)
		if prev != nil {
			mainRoutine.Edges = append(mainRoutine.Edges, Edge{
				ID: "e" + itoa(len(mainRoutine.Edges)), From: prev.ID, FromPort: "out", To: b.ID, ToPort: "in",
			})
		}
	}

	if isSketch {
		known := map[string]string{}
		// Seed the constant table from the whole file scope so setup()/loop()
		// can resolve #define / const / literal globals used as call arguments.
		consts := map[string]string{}
		seed := &revParser{proj: proj, r: mainRoutine, known: known, arduinoConsts: consts}
		for _, line := range strings.Split(scopeText, "\n") {
			seed.captureArduinoConst(line)
		}
		if setupIdx >= 0 {
			tmp := &Routine{ID: "__ino_setup__", Name: "__ino_setup__", Blocks: []*Block{}, Edges: []Edge{}}
			proj.Routines = append(proj.Routines, tmp)
			stats := parseImportedBodyWithConsts(proj, tmp, funcs[setupIdx].Body, known, consts)
			if report != nil {
				report.PatternBlocks += stats.Matched
				report.FallbackBlocks += stats.Fallback
			}
			attachParsedBody(proj, mainRoutine, tmp, true)
			proj.Routines = proj.Routines[:len(proj.Routines)-1]
			if report != nil {
				report.DetectedMain = base + ":" + itoa(funcs[setupIdx].Line)
			}
		}
		var loopBody string
		if loopIdx >= 0 {
			loopBody = strings.TrimSpace(funcs[loopIdx].Body)
		}
		loop := &Block{
			ID:     proj.NextBlockID(),
			Type:   "flow.loop",
			Label:  "loop 主循环",
			Params: map[string]string{"condition": "1"},
		}
		chainTo(loop)
		if loopBody != "" {
			// Parse loop body into a temporary routine, then move its blocks
			// and edges into the main routine as the loop body subgraph.
			tmp := &Routine{ID: "__ino_loop__", Name: "__ino_loop__", Blocks: []*Block{}, Edges: []Edge{}}
			proj.Routines = append(proj.Routines, tmp)
			stats := parseImportedBodyWithConsts(proj, tmp, loopBody, known, consts)
			if report != nil {
				report.PatternBlocks += stats.Matched
				report.FallbackBlocks += stats.Fallback
			}
			attachParsedBody(proj, mainRoutine, tmp, false, loop.ID)
			// Remove the temporary routine.
			proj.Routines = proj.Routines[:len(proj.Routines)-1]
		}
		if report != nil {
			report.Notes = append(report.Notes, "已映射 setup()/loop() 并反解其中的图形积木")
		}
		for i := range funcs {
			if i == setupIdx || i == loopIdx || funcs[i].Name == "main" {
				continue
			}
			b := &Block{
				ID:     proj.NextBlockID(),
				Type:   "code.function",
				Label:  "自定义函数 " + funcs[i].Name,
				Params: map[string]string{"signature": funcs[i].Signature, "code": strings.TrimSpace(funcs[i].Body)},
			}
			mainRoutine.Blocks = append(mainRoutine.Blocks, b)
			if report != nil {
				report.FallbackBlocks++
			}
		}
	} else {
		// Plain C/C++ file without setup/loop: keep all functions as code.function.
		for i := range funcs {
			b := &Block{
				ID:     proj.NextBlockID(),
				Type:   "code.function",
				Label:  "自定义函数 " + funcs[i].Name,
				Params: map[string]string{"signature": funcs[i].Signature, "code": strings.TrimSpace(funcs[i].Body)},
			}
			mainRoutine.Blocks = append(mainRoutine.Blocks, b)
			if report != nil {
				report.FallbackBlocks++
			}
		}
	}

	proj.AutoLayout(mainRoutine)
	if report != nil {
		report.FilesKept = 1
		report.Routines = len(proj.Routines)
		report.Notes = append(report.Notes, "文件作用域变量/宏已放入工程业务代码，#include 已映射为 cfg.include 积木")
	}
	return proj, nil
}

func parseImportedBodyWithConsts(proj *Project, r *Routine, body string, known, consts map[string]string) ReverseStats {
	r.Blocks = []*Block{}
	r.Edges = []Edge{}
	p := &revParser{proj: proj, r: r, known: known, arduinoConsts: consts}
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	p.parseStatements(&revCursor{src: body, pos: 0, end: len(body)})
	if len(r.Blocks) == 0 && strings.TrimSpace(body) != "" {
		b := p.newBlock("code.raw", map[string]string{"code": strings.TrimSpace(body)})
		p.stats.Fallback++
		_ = b
	}
	return p.stats
}

func dedupeEdges(r *Routine) {
	seen := map[string]bool{}
	out := r.Edges[:0]
	for _, e := range r.Edges {
		key := e.From + "\x00" + e.FromPort + "\x00" + e.To + "\x00" + e.ToPort
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	r.Edges = out
}

// attachParsedBody moves a parsed subgraph into the main routine and connects
// its roots either to the tail of the main chain (chained) or to a loop body port.
func attachParsedBody(proj *Project, main *Routine, body *Routine, chained bool, loopID ...string) {
	var prev *Block
	if chained && len(main.Blocks) > 0 {
		prev = main.Blocks[len(main.Blocks)-1]
	}
	main.Blocks = append(main.Blocks, body.Blocks...)
	for _, e := range body.Edges {
		proj.AddEdge(main, e.From, e.FromPort, e.To, e.ToPort)
	}
	incoming := map[string]bool{}
	for _, e := range body.Edges {
		incoming[e.To] = true
	}
	from, port := "", "out"
	if chained {
		from, port = prev.ID, "out"
	} else if len(loopID) > 0 {
		from, port = loopID[0], "body"
	}
	for _, b := range body.Blocks {
		if !incoming[b.ID] && from != "" {
			proj.AddEdge(main, from, port, b.ID, "in")
		}
	}
}

func extLower(p string) string {
	i := strings.LastIndexByte(p, '.')
	if i < 0 {
		return ""
	}
	return strings.ToLower(p[i:])
}

// splitFileScopeAroundFuncs returns the source text outside all parsed function
// bodies, keeping preprocessor directives and declarations intact. It mirrors
// ExtractCFunctions' top-level brace scan so the boundary is exact.
func splitFileScopeAroundFuncs(text string, _ []CFunc) (string, string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	n := len(text)
	start := 0
	var scope strings.Builder
	for i := 0; i < n; {
		c := text[i]
		if i+1 < n && c == '/' && text[i+1] == '/' {
			for i < n && text[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < n && c == '/' && text[i+1] == '*' {
			i += 2
			for i+1 < n && !(text[i] == '*' && text[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
				if text[i] == '\\' {
					i += 2
					continue
				}
				if text[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if preprocLineAt(text, i) {
			lineEnd := skipPreprocLine(text, i)
			stmt := strings.TrimSpace(text[start:lineEnd])
			if stmt != "" {
				scope.WriteString(stmt + "\n")
			}
			i = lineEnd
			start = lineEnd
			continue
		}
		if c == '{' {
			headerRaw := text[start:i]
			_, _, ok := parseFuncHeader(headerRaw)
			closeIdx, found := findMatchingBrace(text, i)
			if found {
				if ok {
					// Function definition: emit a forward declaration so
					// setup()/loop() in the config header can call helpers.
					scope.WriteString(forwardDeclFromHeader(headerRaw))
				}
				i = closeIdx + 1
				start = i
				continue
			}
			break
		}
		if c == ';' {
			stmt := strings.TrimSpace(text[start : i+1])
			if stmt != ";" && stmt != "" {
				scope.WriteString(stmt + "\n")
			}
			start = i + 1
			i++
			continue
		}
		i++
	}
	return scope.String(), ""
}

// forwardDeclFromHeader turns a parsed function header into a prototype so
// setup()/loop() in the config header can call helper functions defined later.
func forwardDeclFromHeader(headerRaw string) string {
	_, sig, ok := parseFuncHeader(headerRaw)
	if !ok {
		return ""
	}
	return sig + ";\n"
}

// splitIncludesAndConfig separates #include directives from the rest of the
// file-scope declarations, so headers can become cfg.include blocks while
// constants and globals go into project businessCode.
// collectTopLevelIncludes extracts #include directives from lines that fall
// outside every parsed function body, preserving order and deduplicating.
func collectTopLevelIncludes(text string, funcs []CFunc) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	inFunc := make([]bool, len(lines))
	for _, f := range funcs {
		openLine := f.Line - 1
		bodyLines := strings.Count(f.Body, "\n") + 1
		for l := openLine; l < openLine+bodyLines+2 && l < len(inFunc); l++ {
			inFunc[l] = true
		}
	}
	includes := []string{}
	seen := map[string]bool{}
	for i, line := range lines {
		if inFunc[i] {
			continue
		}
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, "#include ") {
			h := strings.TrimSpace(strings.TrimPrefix(tr, "#include "))
			if h != "" && !seen[h] {
				seen[h] = true
				includes = append(includes, h)
			}
		}
	}
	return includes
}

func splitIncludesAndConfig(scope string) ([]string, string) {
	includes := []string{}
	var config []string
	seen := map[string]bool{}
	for _, line := range strings.Split(scope, "\n") {
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, "#include ") {
			h := strings.TrimSpace(strings.TrimPrefix(tr, "#include "))
			if h != "" && !seen[h] {
				seen[h] = true
				includes = append(includes, h)
			}
			continue
		}
		config = append(config, line)
	}
	return includes, strings.TrimSpace(strings.Join(config, "\n"))
}
