package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// AIChatMeta carries UI-side context that is not part of the persisted project
// document (e.g. whether the project has unsaved changes) into the LLM prompt
// and confirmation cards.
type AIChatMeta struct {
	ProjectDirty bool
	ProjectPath  string
}

type aiChatCompletionFunc func(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error)

var aiChatDefaultCompletion aiChatCompletionFunc = callAIChat

// aiChatAction is the generic JSON action produced by the conversational LLM.
// Keeping it as a map lets the protocol grow without changing persisted project
// documents from older versions.
type aiChatAction map[string]any

type aiChatProposal struct {
	Title        string
	Summary      string
	ConfirmLabel string
	Actions      []aiChatAction
}

type aiChatParsedResponse struct {
	Reply    string
	Card     *AIChatCard
	Actions  []aiChatAction
	Proposal *aiChatProposal
	Raw      string
}

func aiChatActionType(a aiChatAction) string {
	t := strings.ToLower(strings.TrimSpace(firstAnyString(map[string]any(a), "type", "action", "kind", "op")))
	t = strings.ReplaceAll(strings.ReplaceAll(t, "-", "_"), " ", "_")
	switch t {
	case "generate_project", "create_project", "new_project", "replaceproject", "generate_oled_project", "generate_simple_project":
		return "replace_project"
	case "switchchip", "change_chip", "set_chip":
		return "switch_chip"
	case "add_block", "addblocks", "append_blocks", "insert_blocks":
		return "add_blocks"
	case "update_block", "modify_block", "edit_block", "set_block_params":
		return "update_block"
	case "delete_block", "deleteblocks", "remove_blocks", "remove_block":
		return "delete_blocks"
	case "add_routine", "create_routine", "create_subroutine", "add_subroutine", "new_routine", "new_subroutine":
		return "add_routine"
	case "delete_routine", "remove_routine", "delete_subroutine", "remove_subroutine":
		return "delete_routine"
	case "loop_display", "create_carousel", "loop_display_numbers", "add_loop_display":
		return "create_loop_display"
	case "auto_layout", "relayout", "arrange":
		return "layout"
	case "update_project_meta", "set_project_meta", "rename_project", "set_meta":
		return "update_project_meta"
	}
	return t
}

func aiIsHighRiskAction(a aiChatAction) bool {
	switch aiChatActionType(a) {
	case "replace_project", "switch_chip", "delete_blocks", "delete_routine":
		return true
	}
	return false
}

func aiActionBool(a aiChatAction, key string, def bool) bool {
	v, ok := a[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case bool:
		return t
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n != 0
		}
	case float64:
		return t != 0
	case string:
		low := strings.ToLower(strings.TrimSpace(t))
		if low == "true" || low == "1" || low == "yes" || low == "是" {
			return true
		}
		if low == "false" || low == "0" || low == "no" || low == "否" {
			return false
		}
	}
	return def
}

func aiActionInt(a aiChatAction, keys ...string) int {
	for _, k := range keys {
		if v, ok := a[k]; ok {
			if n, ok := jsonNumberInt(v); ok {
				return n
			}
		}
	}
	return 0
}

func aiActionStringSlice(a aiChatAction, keys ...string) []string {
	for _, k := range keys {
		v, ok := a[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case []any:
			out := make([]string, 0, len(t))
			for _, item := range t {
				if s := jsonScalarToString(item); s != "" {
					out = append(out, s)
				}
			}
			if len(out) > 0 {
				return out
			}
		case string:
			s := strings.TrimSpace(t)
			if s == "" {
				continue
			}
			if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
				if vals, ok := parseCArrayValues(s); ok {
					return vals
				}
			}
			if vals := aiParseArrayValues(s); len(vals) > 0 {
				return vals
			}
			parts := regexp.MustCompile(`[,，\s]+`).Split(s, -1)
			out := []string{}
			for _, p := range parts {
				if p = strings.TrimSpace(p); p != "" {
					out = append(out, p)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return nil
}

func aiActionStringMap(a aiChatAction, keys ...string) map[string]string {
	out := map[string]string{}
	for _, k := range keys {
		v, ok := a[k]
		if !ok || v == nil {
			continue
		}
		if m, ok := v.(map[string]any); ok {
			for mk, mv := range m {
				if s := jsonScalarToString(mv); s != "" {
					out[mk] = s
				}
			}
		}
	}
	return out
}

// ---- Response parsing ----

func aiParseCardMap(v any) *AIChatCard {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	card := &AIChatCard{
		Title:       strings.TrimSpace(firstAnyString(m, "title", "header")),
		Prompt:      strings.TrimSpace(firstAnyString(m, "prompt", "question", "message", "text")),
		AllowInput:  aiActionBool(aiChatAction(m), "allowInput", false) || aiActionBool(aiChatAction(m), "allow_input", false),
		Placeholder: strings.TrimSpace(firstAnyString(m, "placeholder", "inputPlaceholder", "input_placeholder")),
	}
	// Tolerate allow_input / allowinput snake-case fields.
	if !card.AllowInput {
		for _, k := range []string{"allow_input", "allowinput", "allow_text"} {
			if b, ok := m[k].(bool); ok && b {
				card.AllowInput = true
			}
		}
	}
	rawOpts, _ := m["options"].([]any)
	if len(rawOpts) == 0 {
		rawOpts, _ = m["choices"].([]any)
	}
	if len(rawOpts) == 0 {
		// Tolerate object maps like {"A":"时间","B":"温湿度"} for options.
		if optMap, ok := m["options"].(map[string]any); ok && len(optMap) > 0 {
			keys := make([]string, 0, len(optMap))
			for k := range optMap {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				val := strings.TrimSpace(jsonScalarToString(optMap[k]))
				label := strings.TrimSpace(k)
				if label == "" {
					label = val
				}
				if val == "" {
					val = label
				}
				if label != "" {
					rawOpts = append(rawOpts, map[string]any{"label": label, "value": val})
				}
			}
		}
	}
	for _, item := range rawOpts {
		switch t := item.(type) {
		case map[string]any:
			label := strings.TrimSpace(firstAnyString(t, "label", "text", "title", "name"))
			value := strings.TrimSpace(firstAnyString(t, "value", "id", "data"))
			if label == "" {
				label = value
			}
			if value == "" {
				value = label
			}
			if label == "" {
				continue
			}
			card.Options = append(card.Options, AIChatOption{
				Label:       label,
				Value:       value,
				Description: strings.TrimSpace(firstAnyString(t, "description", "desc", "hint")),
			})
		case string:
			s := strings.TrimSpace(t)
			if s != "" {
				card.Options = append(card.Options, AIChatOption{Label: s, Value: s})
			}
		}
	}
	if card.Title == "" && card.Prompt == "" && len(card.Options) == 0 {
		return nil
	}
	return card
}

func aiParseActionList(v any) []aiChatAction {
	var raw []any
	switch t := v.(type) {
	case []any:
		raw = t
	case map[string]any:
		raw = []any{t}
	default:
		return nil
	}
	out := make([]aiChatAction, 0, len(raw))
	for _, item := range raw {
		switch t := item.(type) {
		case map[string]any:
			a := aiChatAction(t)
			// Tolerate {"type":"replace_project","project":{...}} and
			// {"action":{...}} wrappers.
			if inner, ok := a["action"].(map[string]any); ok && aiChatActionType(a) == "" {
				a = aiChatAction(inner)
			}
			if aiChatActionType(a) != "" {
				out = append(out, a)
			}
		}
	}
	return out
}

func aiParseChatResponse(raw string) (*aiChatParsedResponse, error) {
	obj, err := decodeJSONObject(raw)
	if err != nil {
		// Recover models that emit raw tool-call markup (<tool_call> /
		// function_call / <param_key>) instead of the requested JSON object.
		if rec := aiRecoverToolCallResponse(raw); rec != nil {
			return rec, nil
		}
		// Not JSON: keep it as a plain assistant reply instead of failing the
		// whole turn. Recover clickable options when the model wrote a prose
		// question/list, and strip any echoed internal prompt annotations.
		reply, card := aiNormalizePlainReply(raw)
		return &aiChatParsedResponse{Reply: reply, Card: card, Raw: raw}, nil
	}
	resp := &aiChatParsedResponse{
		Reply:   strings.TrimSpace(firstAnyString(obj, "reply", "message", "content", "answer")),
		Card:    aiParseCardMap(obj["card"]),
		Actions: aiParseActionList(obj["actions"]),
		Raw:     raw,
	}
	if resp.Card == nil {
		if c, ok := obj["question_card"].(map[string]any); ok {
			resp.Card = aiParseCardMap(c)
		}
	}
	// Tolerate a bare card object (missing the outer {"card": ...} wrapper).
	if resp.Card == nil {
		if _, hasTitle := obj["title"]; hasTitle || obj["options"] != nil && obj["prompt"] != nil {
			resp.Card = aiParseCardMap(obj)
		}
	}
	// decodeJSONObject may successfully decode a standard tool-call object
	// like {"name":"card","arguments":{...}}; unwrap/recover it.
	if resp.Card == nil && len(resp.Actions) == 0 && resp.Proposal == nil && resp.Reply == "" && aiIsToolCallPayload(raw, obj) {
		if rec := aiRecoverToolCallResponse(raw); rec != nil {
			return rec, nil
		}
	}
	if propRaw, ok := obj["proposal"].(map[string]any); ok {
		prop := &aiChatProposal{
			Title:        strings.TrimSpace(firstAnyString(propRaw, "title", "label")),
			Summary:      strings.TrimSpace(firstAnyString(propRaw, "summary", "description", "detail")),
			ConfirmLabel: strings.TrimSpace(firstAnyString(propRaw, "confirmLabel", "confirm_label", "confirmText", "confirm_text")),
			Actions:      aiParseActionList(propRaw["actions"]),
		}
		if len(prop.Actions) == 0 {
			// proposal may itself be an action object.
			if a := aiParseActionList(propRaw); len(a) > 0 {
				prop.Actions = a
			}
		}
		if len(prop.Actions) > 0 {
			resp.Proposal = prop
		}
	}
	if resp.Proposal == nil {
		if list := aiParseActionList(obj["proposed_actions"]); len(list) > 0 {
			resp.Proposal = &aiChatProposal{Title: "高危操作确认", Summary: "AI 请求执行需要确认的操作", Actions: list}
		}
	}
	resp.Reply = aiStripChatContextArtifacts(resp.Reply)
	if resp.Card == nil && resp.Proposal == nil && len(resp.Actions) == 0 && resp.Reply != "" {
		if cleaned, card := aiNormalizePlainReply(resp.Reply); card != nil {
			resp.Reply, resp.Card = cleaned, card
		}
	}
	if resp.Reply == "" && resp.Card == nil && len(resp.Actions) == 0 && resp.Proposal == nil {
		cleaned, card := aiNormalizePlainReply(raw)
		resp.Reply, resp.Card = cleaned, card
		if resp.Reply == "" && resp.Card == nil {
			resp.Reply = aiStripChatContextArtifacts(raw)
		}
	}
	return resp, nil
}

// ---- Prompt / context building ----

var aiChipTokenRe = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_+\-]{1,}`)

func aiChatCandidateChips(text string, limit int) []*ChipSpec {
	if limit <= 0 {
		limit = 10
	}
	out := []*ChipSpec{}
	seen := map[string]bool{}
	add := func(c *ChipSpec) {
		if c == nil || seen[strings.ToLower(c.Name)] {
			return
		}
		seen[strings.ToLower(c.Name)] = true
		out = append(out, c)
	}
	if exact := DetectChipFromPrompt(text); exact != nil {
		if c := lookupChip(exact.Name); c != nil {
			add(c)
		} else {
			add(exact)
		}
	}
	tokens := aiChipTokenRe.FindAllString(text, -1)
	// Longer alphanumeric tokens first (STM32F103C8T6 before ESP), and keep
	// generic words from flooding the candidate list.
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if len(tok) < 2 {
			continue
		}
		items, _, _, _ := filterChipPicker(tok, chipPickerKindAll, "", 0, limit)
		for i := range items {
			if len(out) >= limit {
				break
			}
			add(lookupChip(items[i].Name))
		}
		if len(out) >= limit {
			break
		}
	}
	// If the user speaks Chinese without an ASCII family token, offer popular
	// curated parts as clickable examples; allowInput stays true on the card.
	if len(out) == 0 {
		for _, c := range chipDB {
			if len(out) >= limit {
				break
			}
			if c.Popular {
				add(c)
			}
		}
		for _, c := range chipDB {
			if len(out) >= limit {
				break
			}
			add(c)
		}
	}
	return out
}

func aiChatBlockCatalogForPrompt() string {
	var b strings.Builder
	for _, d := range blockDefs {
		if d.Hidden {
			continue
		}
		b.WriteString(d.Type + " | " + d.Name + " | " + d.Category)
		if d.Description != "" {
			b.WriteString(" | " + truncateText(blockDescription(d), 90))
		}
		b.WriteString(" | params:")
		if len(d.Params) == 0 {
			b.WriteString(" none")
		}
		for _, p := range d.Params {
			b.WriteString(" " + p.Key + "=" + p.Default)
			if len(p.Options) > 0 && len(p.Options) <= 10 {
				b.WriteString("[" + strings.Join(p.Options, "|") + "]")
			}
			if p.Dynamic != "" {
				b.WriteString("[chip." + p.Dynamic + "]")
			}
			if p.Kind == "module" {
				b.WriteString("[module]")
			}
			if p.Kind == "component" {
				b.WriteString("[component]")
			}
			b.WriteString(";")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func aiChatBlockCatalogCompactForPrompt() string {
	var b strings.Builder
	for _, d := range blockDefs {
		if d.Hidden {
			continue
		}
		b.WriteString(d.Type + " | " + d.Name + " | params:")
		if len(d.Params) == 0 {
			b.WriteString(" none")
		}
		for _, p := range d.Params {
			b.WriteString(" " + p.Key + "=" + p.Default)
			if len(p.Options) > 0 && len(p.Options) <= 8 {
				b.WriteString("[" + strings.Join(p.Options, "|") + "]")
			}
			if p.Kind == "module" {
				b.WriteString("[module]")
			}
			if p.Kind == "component" {
				b.WriteString("[component]")
			}
			b.WriteString(";")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func aiTruncateUTF8Bytes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if len(s) <= max {
		return s
	}
	cut := s[:max]
	for len(cut) > 0 {
		r, size := utf8.DecodeLastRuneInString(cut)
		if r != utf8.RuneError || size != 1 {
			break
		}
		cut = cut[:len(cut)-1]
	}
	return cut
}

func aiTruncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func aiChatProjectSnapshot(p *Project) string {
	if p == nil {
		return "{}"
	}
	type snapBlock struct {
		ID     string            `json:"id"`
		Type   string            `json:"type"`
		Label  string            `json:"label"`
		Params map[string]string `json:"params,omitempty"`
	}
	type snapEdge struct {
		From     string `json:"from"`
		FromPort string `json:"fromPort"`
		To       string `json:"to"`
		ToPort   string `json:"toPort"`
	}
	type snapRoutine struct {
		ID        string      `json:"id"`
		Name      string      `json:"name"`
		Signature string      `json:"signature,omitempty"`
		IsMain    bool        `json:"isMain,omitempty"`
		Blocks    []snapBlock `json:"blocks"`
		Edges     []snapEdge  `json:"edges"`
	}
	type snapProject struct {
		Name        string        `json:"name"`
		Chip        string        `json:"chip"`
		Description string        `json:"description,omitempty"`
		Routines    []snapRoutine `json:"routines"`
	}
	sp := snapProject{Name: p.Name, Chip: p.Chip, Description: p.Description}
	for _, r := range p.Routines {
		sr := snapRoutine{ID: r.ID, Name: r.Name, Signature: r.Signature, IsMain: r.ID == p.MainRoutine}
		for _, b := range r.Blocks {
			if len(sr.Blocks) >= 160 {
				break
			}
			params := map[string]string{}
			for k, v := range b.Params {
				if strings.TrimSpace(v) != "" {
					params[k] = truncateText(v, 160)
				}
			}
			sr.Blocks = append(sr.Blocks, snapBlock{ID: b.ID, Type: b.Type, Label: BlockLabel(b, p), Params: params})
		}
		for _, e := range r.Edges {
			sr.Edges = append(sr.Edges, snapEdge{From: e.From, FromPort: e.FromPort, To: e.To, ToPort: e.ToPort})
		}
		sp.Routines = append(sp.Routines, sr)
	}
	raw, err := json.MarshalIndent(sp, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func aiChatSystemPrompt(p *Project, meta AIChatMeta, candidateText string) string {
	chip := ""
	if p != nil {
		chip = p.Chip
	}
	if chip == "" {
		chip = DefaultChipName
	}
	chipSpec := lookupChip(chip)
	chipLine := chip
	if chipSpec != nil {
		chipLine = fmt.Sprintf("%s（%s，%s，%dKB Flash / %dKB RAM，封装 %s）", chipSpec.Name, chipSpec.Vendor, chipSpec.Core, chipSpec.FlashKB, chipSpec.RAMKB, chipSpec.Package)
	}
	candidates := aiChatCandidateChips(candidateText, 10)
	var cand strings.Builder
	for _, c := range candidates {
		cand.WriteString(fmt.Sprintf("- %s · %s · %s · %s · %dKB Flash / %dKB RAM\n", c.Name, c.Vendor, c.Core, c.Package, c.FlashKB, c.RAMKB))
	}
	if cand.Len() == 0 {
		cand.WriteString("- （本轮没有检索到候选，请让用户输入完整型号或使用允许输入卡片）\n")
	}
	dirtyNote := "当前工程没有未保存提示。"
	if meta.ProjectDirty {
		dirtyNote = "⚠ 当前工程有未保存修改：界面会在确认卡片里自动提醒用户先保存。你仍必须正常推进流程——该提问就返回 card，信息齐全就返回 proposal；绝不能只回复“好的。”或只重复“当前工程有未保存修改”而不带 card/proposal/actions。"
	}
	modules := strings.Join(ModuleNamesForCategory(""), ", ")
	tpl := lazyChunkString(lazyAssetKindAIPrompts, "ai_chat_system")
	snapshot := aiChatProjectSnapshot(p)
	if len(snapshot) > 16000 {
		snapshot = aiTruncateUTF8Bytes(snapshot, 16000) + "\n…（工程快照已截断）"
	}
	// The EdgeOne AI gateway rejects a single message longer than 60,000
	// characters ("单条对话内容过长"). The full block catalog + system prompt is
	// already ~64k chars, so fall back to a compact catalog and enforce a safe
	// byte budget before sending the request.
	const maxSystemBytes = 58000
	system := fmt.Sprintf(tpl, chipLine, snapshot, cand.String(), dirtyNote, modules, aiChatBlockCatalogForPrompt())
	if len(system) <= maxSystemBytes {
		return system
	}
	system = fmt.Sprintf(tpl, chipLine, snapshot, cand.String(), dirtyNote, modules, aiChatBlockCatalogCompactForPrompt())
	if len(system) <= maxSystemBytes {
		return system
	}
	base := fmt.Sprintf(tpl, chipLine, snapshot, cand.String(), dirtyNote, modules, "")
	room := maxSystemBytes - len(base)
	if room < 256 {
		return aiTruncateUTF8Bytes(base, maxSystemBytes)
	}
	compact := aiChatBlockCatalogCompactForPrompt()
	cut := aiTruncateUTF8Bytes(compact, room-80)
	if idx := strings.LastIndex(cut, "\n"); idx > 0 {
		cut = cut[:idx]
	}
	cut += "\n…（积木目录已按上下文长度截断）\n"
	system = fmt.Sprintf(tpl, chipLine, snapshot, cand.String(), dirtyNote, modules, cut)
	if len(system) > maxSystemBytes {
		system = aiTruncateUTF8Bytes(system, maxSystemBytes)
	}
	return system
}

func AIChatBuildRequestMessages(p *Project, meta AIChatMeta) []map[string]string {
	if p == nil {
		return nil
	}
	lastUser := ""
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		if p.AIChat[i].Role == "user" {
			lastUser = p.AIChat[i].Content
			break
		}
	}
	systemContent := aiChatSystemPrompt(p, meta, lastUser)
	msgs := []map[string]string{{"role": "system", "content": systemContent}}
	start := 0
	if len(p.AIChat) > 30 {
		start = len(p.AIChat) - 30
	}
	history := make([]map[string]string, 0, len(p.AIChat)-start)
	for _, m := range p.AIChat[start:] {
		role := m.Role
		if role != "user" && role != "assistant" {
			role = "user"
		}
		content := aiStripChatContextArtifacts(strings.TrimSpace(m.Content))
		if role == "assistant" {
			content = aiStripPendingOpHistorySuffix(content)
		}
		if len([]rune(content)) > 3000 {
			content = aiTruncateRunes(content, 3000)
		}
		history = append(history, map[string]string{"role": role, "content": content})
	}
	// Keep the gateway's total request under 120k chars: our byte budget is
	// deliberately conservative (Chinese UTF-8 is 3 bytes per JS char).
	const maxRequestBytes = 114000
	budget := maxRequestBytes - len(systemContent)
	kept := make([]map[string]string, 0, len(history))
	for i := len(history) - 1; i >= 0; i-- {
		item := history[i]
		if len(kept) >= 34 {
			break
		}
		need := len(item["content"])
		if need > budget {
			if len(kept) > 0 {
				break
			}
			item["content"] = aiTruncateUTF8Bytes(item["content"], budget-32)
			need = len(item["content"])
			if need <= 0 {
				continue
			}
		}
		kept = append(kept, item)
		budget -= need
	}
	for i := len(kept) - 1; i >= 0; i-- {
		msgs = append(msgs, kept[i])
	}
	return msgs
}

func aiChatLatestCardLabel(p *Project, value string) string {
	if _, card := aiChatLatestActionableCard(p); card != nil {
		for _, opt := range card.Options {
			if opt.Value == value {
				return opt.Label
			}
		}
	}
	return value
}

// ---- Finalization / history helpers ----

func aiChatFinalize(p *Project, reply string, card *AIChatCard, kind string, base AIChatResult) AIChatResult {
	reply = aiStripChatContextArtifacts(reply)
	if kind == "" {
		kind = "text"
	}
	if card != nil {
		kind = "card"
		if card.ID == "" {
			card.ID = fmt.Sprintf("card-%d", len(p.AIChat)+1)
		}
		if aiReplyIsBareAck(reply) || strings.TrimSpace(reply) == "" {
			if strings.HasPrefix(card.ID, "confirm-") {
				reply = "请点击下方确认卡片中的按钮继续执行。"
			} else if strings.TrimSpace(card.Title) != "" {
				reply = "请在下方卡片中选择或确认：" + card.Title
			} else {
				reply = "请点击下方卡片继续。"
			}
		}
	}
	msg := AIChatMessage{
		ID:      fmt.Sprintf("msg-%d", len(p.AIChat)+1),
		Role:    "assistant",
		Content: reply,
		At:      aiNow(),
		Kind:    kind,
		Card:    card,
	}
	p.AIChat = append(p.AIChat, msg)
	res := base
	res.Reply = reply
	res.Card = card
	if res.Summary == "" {
		res.Summary = firstLine(reply)
	}
	return res
}

// ---- Actions execution ----

func aiActionRoutine(p *Project, a aiChatAction) *Routine {
	if p == nil {
		return nil
	}
	if id := strings.TrimSpace(firstAnyString(map[string]any(a), "routineId", "routine_id", "routine")); id != "" {
		if r := p.RoutineByID(id); r != nil {
			return r
		}
	}
	if name := strings.TrimSpace(firstAnyString(map[string]any(a), "routineName", "routine_name", "subroutine", "subroutineName")); name != "" {
		if r := p.RoutineByName(name); r != nil {
			return r
		}
	}
	return p.Main()
}

func aiFindAnchorBlock(r *Routine, afterID string, afterOLED bool) *Block {
	if r == nil {
		return nil
	}
	if afterID != "" && !strings.EqualFold(afterID, "last") && !strings.EqualFold(afterID, "oled") && !strings.EqualFold(afterID, "tail") {
		for _, b := range r.Blocks {
			if b.ID == afterID {
				return b
			}
		}
	}
	if afterOLED || strings.EqualFold(afterID, "oled") {
		for i := len(r.Blocks) - 1; i >= 0; i-- {
			b := r.Blocks[i]
			if oledEffectiveShowBlock(b) != nil {
				return b
			}
		}
	}
	if afterID == "" || strings.EqualFold(afterID, "last") || strings.EqualFold(afterID, "tail") {
		// Pick a leaf block with an outgoing "out" port and no outgoing edge.
		hasOut := map[string]bool{}
		for _, e := range r.Edges {
			hasOut[e.From] = true
		}
		for i := len(r.Blocks) - 1; i >= 0; i-- {
			b := r.Blocks[i]
			def := BlockDefByType(b.Type)
			if def != nil && hasPort(def, true, "out") && !hasOut[b.ID] {
				return b
			}
		}
	}
	return nil
}

func aiParseActionBlocks(a aiChatAction) ([]aiBlockEntry, []string, error) {
	rawBlocks, ok := a["blocks"]
	if !ok || rawBlocks == nil {
		if single, ok := a["block"]; ok && single != nil {
			rawBlocks = []any{single}
		} else {
			return nil, nil, fmt.Errorf("动作缺少 blocks")
		}
	}
	if s, ok := rawBlocks.(string); ok {
		rawBlocks = []any{map[string]any{"type": s}}
	}
	if m, ok := rawBlocks.(map[string]any); ok {
		rawBlocks = []any{m}
	}
	entries, warnings, err := parseBlockPlans(map[string]any{"blocks": rawBlocks})
	if err != nil {
		return nil, warnings, err
	}
	return entries, warnings, nil
}

func aiApplyEdgesToRoutine(p *Project, r *Routine, blocks []*Block, rawEdges any) int {
	if p == nil || r == nil || len(blocks) == 0 {
		return 0
	}
	edgesRaw, _ := rawEdges.([]any)
	edgeCount := 0
	if len(edgesRaw) > 0 {
		for _, e := range edgesRaw {
			var fromIdx, toIdx int
			var fromPort, toPort string
			var fromOK, toOK bool
			switch ev := e.(type) {
			case []any:
				if len(ev) >= 2 {
					fromIdx, fromOK = jsonNumberInt(ev[0])
					toIdx, toOK = jsonNumberInt(ev[1])
				}
				if len(ev) >= 3 {
					if s, ok := ev[2].(string); ok {
						fromPort = s
					}
				}
				if len(ev) >= 4 {
					if s, ok := ev[3].(string); ok {
						toPort = s
					}
				}
				if len(ev) == 3 {
					if _, ok := ev[1].(string); ok {
						if idx, ok2 := jsonNumberInt(ev[2]); ok2 {
							fromPort = jsonScalarToString(ev[1])
							toIdx = idx
							toOK = true
						}
					}
				}
			case map[string]any:
				fromIdx, fromOK = jsonNumberInt(ev["from"])
				if !fromOK {
					fromIdx, fromOK = jsonNumberInt(ev["source"])
				}
				toIdx, toOK = jsonNumberInt(ev["to"])
				if !toOK {
					toIdx, toOK = jsonNumberInt(ev["target"])
				}
				fromPort = firstAnyString(ev, "fromPort", "from_port", "sourcePort", "source_port", "outPort")
				toPort = firstAnyString(ev, "toPort", "to_port", "targetPort", "target_port", "inPort")
			default:
				continue
			}
			if !fromOK || !toOK || fromIdx == toIdx || fromIdx < 0 || toIdx < 0 || fromIdx >= len(blocks) || toIdx >= len(blocks) {
				continue
			}
			fb, tb := blocks[fromIdx], blocks[toIdx]
			if fb == nil || tb == nil {
				continue
			}
			fdef, tdef := BlockDefByType(fb.Type), BlockDefByType(tb.Type)
			if fromPort == "" {
				fromPort = defaultFromPort(fdef)
			}
			if toPort == "" {
				toPort = defaultToPort(tdef)
			}
			if !hasPort(fdef, true, fromPort) {
				fromPort = defaultFromPort(fdef)
			}
			if !hasPort(tdef, false, toPort) {
				toPort = defaultToPort(tdef)
			}
			if edge := p.AddEdge(r, fb.ID, fromPort, tb.ID, toPort); edge != nil {
				edgeCount++
			}
		}
	}
	if edgeCount == 0 && len(blocks) > 1 {
		for i := 0; i < len(blocks)-1; i++ {
			fb, tb := blocks[i], blocks[i+1]
			fdef, tdef := BlockDefByType(fb.Type), BlockDefByType(tb.Type)
			fp := defaultFromPort(fdef)
			tp := defaultToPort(tdef)
			if p.AddEdge(r, fb.ID, fp, tb.ID, tp) != nil {
				edgeCount++
			}
		}
	}
	return edgeCount
}

func aiAttachBlocksAfterAnchor(p *Project, r *Routine, anchor, first, last *Block) {
	if p == nil || r == nil || anchor == nil || first == nil {
		return
	}
	adef := BlockDefByType(anchor.Type)
	anchorPort := "out"
	if !hasPort(adef, true, anchorPort) {
		anchorPort = defaultFromPort(adef)
		if !hasPort(adef, true, anchorPort) {
			return
		}
	}
	oldIdx := -1
	oldTarget, oldTargetPort := "", ""
	for i, e := range r.Edges {
		if e.From == anchor.ID && e.FromPort == anchorPort {
			oldIdx = i
			oldTarget, oldTargetPort = e.To, e.ToPort
			break
		}
	}
	if oldIdx >= 0 {
		r.Edges = append(r.Edges[:oldIdx], r.Edges[oldIdx+1:]...)
	}
	p.AddEdge(r, anchor.ID, anchorPort, first.ID, "in")
	if oldTarget != "" && last != nil {
		ldef := BlockDefByType(last.Type)
		if hasPort(ldef, true, "out") {
			p.AddEdge(r, last.ID, "out", oldTarget, oldTargetPort)
		}
	}
}

func aiCreateBlocksInRoutine(p *Project, r *Routine, entries []aiBlockEntry) []*Block {
	blocks := make([]*Block, 0, len(entries))
	chip := lookupChip(p.Chip)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	for _, ent := range entries {
		b := p.AddBlock(r, ent.Plan.Type, 0, 0)
		if b == nil {
			continue
		}
		if strings.TrimSpace(ent.Plan.Label) != "" {
			b.Label = ent.Plan.Label
		}
		for k, v := range ent.Plan.Params {
			if strings.TrimSpace(v) != "" {
				b.Params[k] = v
			}
		}
		if b.Type == "oled.show" && strings.TrimSpace(ent.Plan.Params["text"]) == "" {
			if v := strings.TrimSpace(ent.Plan.Params["value"]); v != "" {
				b.Params["text"] = v
			}
		}
		NormalizeBlockParams(b, chip, p, r)
		p.assignBlockAutomation(b)
		blocks = append(blocks, b)
	}
	return blocks
}

func aiExecuteReplaceProject(p *Project, a aiChatAction) (changed, replaced bool, routineID, summary string, err error) {
	if p == nil {
		return false, false, "", "", fmt.Errorf("没有打开的工程")
	}
	spec := map[string]any(a)
	if nested, ok := a["project"].(map[string]any); ok {
		merged := map[string]any{}
		for k, v := range nested {
			merged[k] = v
		}
		for k, v := range a {
			if k != "project" && k != "type" {
				if _, exists := merged[k]; !exists {
					merged[k] = v
				}
			}
		}
		spec = merged
	}
	chipName := strings.TrimSpace(firstAnyString(spec, "chip", "chipName", "chip_name", "mcu", "target"))
	if chipName == "" {
		chipName = p.Chip
	}
	chip := lookupChip(chipName)
	if chip == nil {
		return false, false, "", "", fmt.Errorf("芯片库中找不到型号 %s，请让用户确认完整芯片型号", chipName)
	}
	// Resolve aliases like ESP8266 -> ESP8266EX via DetectChipFromPrompt or catalog.
	if chip.Name == "" {
		return false, false, "", "", fmt.Errorf("芯片型号无效：%s", chipName)
	}
	if _, hasBlocks := spec["blocks"]; !hasBlocks {
		return false, false, "", "", fmt.Errorf("replace_project 缺少 blocks 数组")
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return false, false, "", "", err
	}
	res, err := parseAILayout(string(raw), chip, p)
	if err != nil {
		return false, false, "", "", err
	}
	oldName := p.Name
	aiPreserveChatAndApply(p, res.Project)
	if p.Name == "" {
		p.Name = "ai_project"
	}
	_ = oldName
	return true, true, p.MainRoutine, fmt.Sprintf("生成新工程 %s（%s，%d 个积木%s）", p.Name, p.Chip, len(p.Main().Blocks), aiFallbackNotice(res.Warnings)), nil
}

func aiExecuteAddBlocks(p *Project, a aiChatAction, confirmed bool) (bool, string, string, *Routine, error) {
	r := aiActionRoutine(p, a)
	if r == nil {
		return false, "", "", nil, fmt.Errorf("找不到目标子程序")
	}
	entries, warnings, err := aiParseActionBlocks(a)
	if err != nil {
		return false, "", strings.Join(warnings, "；"), r, err
	}
	created := aiCreateBlocksInRoutine(p, r, entries)
	if len(created) == 0 {
		return false, "", strings.Join(warnings, "；"), r, fmt.Errorf("没有可添加的有效积木")
	}
	edges := aiApplyEdgesToRoutine(p, r, created, a["edges"])
	afterID := strings.TrimSpace(firstAnyString(map[string]any(a), "afterBlockId", "after_block_id", "after", "afterId", "insertAfter"))
	attachOLED := aiActionBool(a, "attachAfterOled", false) || aiActionBool(a, "attachAfterOLED", false) || aiActionBool(a, "afterOled", false)
	anchor := aiFindAnchorBlock(r, afterID, attachOLED)
	if anchor != nil && afterID != "" || anchor != nil && attachOLED {
		aiAttachBlocksAfterAnchor(p, r, anchor, created[0], created[len(created)-1])
	} else if anchor != nil && afterID == "" && !attachOLED {
		// Default append after the tail block when no explicit anchor was given.
		aiAttachBlocksAfterAnchor(p, r, anchor, created[0], created[len(created)-1])
	}
	normalizeOLEDFontBlockOrder(p, r)
	if aiActionBool(a, "layout", true) {
		p.AutoLayout(r)
	}
	summary := fmt.Sprintf("向 %s 添加 %d 个积木%s", r.Name, len(created), aiFallbackNotice(warnings))
	if edges == 0 && len(created) > 1 {
		summary += "（顺序连线）"
	}
	if len(warnings) > 0 {
		summary += "；" + strings.Join(warnings, "；")
	}
	return true, r.ID, summary, r, nil
}

func aiExecuteUpdateBlock(p *Project, a aiChatAction) (bool, string, string, error) {
	if p == nil {
		return false, "", "", fmt.Errorf("没有打开的工程")
	}
	blockID := strings.TrimSpace(firstAnyString(map[string]any(a), "blockId", "block_id", "id", "targetBlockId"))
	if blockID == "" {
		return false, "", "", fmt.Errorf("update_block 缺少 blockId")
	}
	r, b, _ := p.FindBlock(blockID)
	if b == nil {
		return false, "", "", fmt.Errorf("找不到积木 %s", blockID)
	}
	if label := strings.TrimSpace(firstAnyString(map[string]any(a), "label", "newLabel", "new_label")); label != "" {
		b.Label = label
	}
	params := aiActionStringMap(a, "params", "config", "values")
	if len(params) == 0 {
		// Also accept direct parameter keys on the action object.
		for k, v := range a {
			switch k {
			case "type", "blockId", "block_id", "id", "targetBlockId", "routineId", "routine_id", "label", "newLabel", "new_label", "params", "config", "values":
				continue
			default:
				if s := jsonScalarToString(v); s != "" {
					params[k] = s
				}
			}
		}
	}
	if len(params) == 0 {
		return false, "", "", fmt.Errorf("update_block 缺少要修改的参数")
	}
	def := BlockDefByType(b.Type)
	known := map[string]bool{}
	if def != nil {
		for _, pd := range def.Params {
			known[pd.Key] = true
		}
	}
	canonical := make(map[string]string, len(params))
	for k, v := range params {
		ck := aiCanonicalParamKey(k)
		if def != nil && !known[ck] {
			if aiLooksLikePinParamKey(k) {
				return false, "", "", fmt.Errorf("积木 %s 不支持引脚参数 %s", b.Type, k)
			}
			// Ignore unknown non-pin fields instead of silently writing unused parameters.
			continue
		}
		canonical[ck] = v
	}
	if len(canonical) == 0 {
		return false, "", "", fmt.Errorf("update_block 没有可应用到积木 %s 的有效参数", b.Type)
	}
	chip := lookupChip(p.Chip)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	changed := false
	for k, v := range canonical {
		v = strings.TrimSpace(v)
		if v == "" {
			if b.Params[k] != "" {
				delete(b.Params, k)
				changed = true
			}
		} else if b.Params[k] != v {
			b.Params[k] = v
			changed = true
		}
	}
	if !changed {
		return false, r.ID, fmt.Sprintf("积木 %s 参数未变化", BlockLabel(b, p)), nil
	}
	NormalizeBlockParams(b, chip, p, r)
	p.AutoLayout(r)
	return true, r.ID, fmt.Sprintf("修改积木 %s（%s）", BlockLabel(b, p), r.Name), nil
}

func aiActionDeleteBlocks(p *Project, a aiChatAction) (bool, string, string, error) {
	if p == nil {
		return false, "", "", fmt.Errorf("没有打开的工程")
	}
	ids := aiActionStringSlice(a, "blockIds", "block_ids", "ids")
	if len(ids) == 0 {
		if id := strings.TrimSpace(firstAnyString(map[string]any(a), "blockId", "block_id", "id")); id != "" {
			ids = []string{id}
		}
	}
	if len(ids) == 0 {
		return false, "", "", fmt.Errorf("delete_blocks 缺少 blockIds")
	}
	r := aiActionRoutine(p, a)
	remove := map[string]bool{}
	for _, id := range ids {
		remove[id] = true
	}
	found := 0
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if remove[b.ID] {
				found++
			}
		}
	}
	if found == 0 {
		return false, "", "", fmt.Errorf("找不到要删除的积木")
	}
	for _, rr := range p.Routines {
		kept := make([]*Block, 0, len(rr.Blocks))
		for _, b := range rr.Blocks {
			if !remove[b.ID] {
				kept = append(kept, b)
			}
		}
		if len(kept) == len(rr.Blocks) {
			continue
		}
		rr.Blocks = kept
		edges := make([]Edge, 0, len(rr.Edges))
		for _, e := range rr.Edges {
			if !remove[e.From] && !remove[e.To] {
				edges = append(edges, e)
			}
		}
		rr.Edges = edges
	}
	rid := p.MainRoutine
	if r != nil {
		rid = r.ID
	}
	return true, rid, fmt.Sprintf("删除 %d 个积木", found), nil
}

func aiExecuteAddRoutine(p *Project, a aiChatAction) (bool, string, string, error) {
	if p == nil {
		return false, "", "", fmt.Errorf("没有打开的工程")
	}
	name := strings.TrimSpace(firstAnyString(map[string]any(a), "name", "routineName", "routine_name", "subroutine"))
	if name == "" {
		return false, "", "", fmt.Errorf("add_routine 缺少 name")
	}
	if existing := p.RoutineByName(name); existing != nil {
		return false, "", "", fmt.Errorf("子程序 %s 已存在，请用其他名字或先删除旧子程序", name)
	}
	entries, warnings, err := aiParseActionBlocks(a)
	if err != nil {
		return false, "", strings.Join(warnings, "；"), err
	}
	r := p.AddRoutine(name)
	sig := strings.TrimSpace(firstAnyString(map[string]any(a), "signature", "proto"))
	if sig == "" {
		sig = "void " + sanitizeCIdent(r.Name) + "(void)"
	}
	r.Signature = sig
	created := aiCreateBlocksInRoutine(p, r, entries)
	if len(created) == 0 {
		p.RemoveRoutine(r.ID)
		return false, "", strings.Join(warnings, "；"), fmt.Errorf("子程序没有有效积木")
	}
	aiApplyEdgesToRoutine(p, r, created, a["edges"])
	normalizeOLEDFontBlockOrder(p, r)
	attach := aiActionBool(a, "attachAfterOled", false) || aiActionBool(a, "attachAfterOLED", false) || aiActionBool(a, "callAfterOled", false)
	if attach {
		if call := AttachRoutineAfterOLED(p, r.ID); call != nil {
			p.AutoLayout(p.Main())
		}
	}
	if aiActionBool(a, "layout", true) {
		p.AutoLayout(r)
	}
	summary := fmt.Sprintf("创建子程序 %s（%d 个积木）", r.Name, len(created))
	if attach {
		summary += "，已自动接在 OLED 显示之后"
	}
	if len(warnings) > 0 {
		summary += "；" + strings.Join(warnings, "；")
	}
	return true, r.ID, summary, nil
}

func aiActionDeleteRoutine(p *Project, a aiChatAction) (bool, string, string, error) {
	if p == nil {
		return false, "", "", fmt.Errorf("没有打开的工程")
	}
	id := strings.TrimSpace(firstAnyString(map[string]any(a), "routineId", "routine_id", "id"))
	name := strings.TrimSpace(firstAnyString(map[string]any(a), "routineName", "routine_name", "name"))
	var r *Routine
	if id != "" {
		r = p.RoutineByID(id)
	}
	if r == nil && name != "" {
		r = p.RoutineByName(name)
	}
	if r == nil {
		return false, "", "", fmt.Errorf("找不到要删除的子程序")
	}
	if r.ID == p.MainRoutine {
		return false, "", "", fmt.Errorf("不能删除主程序")
	}
	display := r.Name
	if !p.RemoveRoutine(r.ID) {
		return false, "", "", fmt.Errorf("无法删除子程序 %s", display)
	}
	return true, p.MainRoutine, fmt.Sprintf("删除子程序 %s", display), nil
}

func aiExecuteCreateLoopDisplay(p *Project, a aiChatAction) (bool, string, string, error) {
	if p == nil {
		return false, "", "", fmt.Errorf("没有打开的工程")
	}
	values := aiActionStringSlice(a, "values", "array", "items", "numbers")
	if len(values) == 0 {
		values = []string{"123", "456", "789"}
	}
	delayMS := aiActionInt(a, "delayMs", "delay_ms", "delay", "intervalMs")
	if delayMS <= 0 {
		delayMS = 5000
	}
	font := strings.TrimSpace(firstAnyString(map[string]any(a), "font", "fontSize", "font_size"))
	if font == "" {
		font = "16x16"
	}
	line := strings.TrimSpace(firstAnyString(map[string]any(a), "line", "row"))
	if line == "" {
		line = "1"
	}
	// Inherit existing OLED settings if the action did not specify them.
	if strings.TrimSpace(firstAnyString(map[string]any(a), "font", "fontSize", "font_size")) == "" || strings.TrimSpace(firstAnyString(map[string]any(a), "line", "row")) == "" {
		for _, r := range p.Routines {
			for _, b := range r.Blocks {
				if show := oledEffectiveShowBlock(b); show != nil {
					if f := strings.TrimSpace(show.Params["font"]); f != "" && strings.TrimSpace(firstAnyString(map[string]any(a), "font", "fontSize", "font_size")) == "" {
						font = f
					}
					if l := strings.TrimSpace(show.Params["line"]); l != "" && strings.TrimSpace(firstAnyString(map[string]any(a), "line", "row")) == "" {
						line = l
					}
				}
			}
		}
	}
	r := CreateLoopDisplayNumbersRoutine(p, values, delayMS, font, line)
	if r == nil {
		return false, "", "", fmt.Errorf("创建轮播子程序失败")
	}
	attach := aiActionBool(a, "attachAfterOled", true) || aiActionBool(a, "attachAfterOLED", true)
	attached := false
	if attach {
		if call := AttachRoutineAfterOLED(p, r.ID); call != nil {
			attached = true
			p.AutoLayout(p.Main())
		}
	}
	summary := fmt.Sprintf("创建子程序 %s：数组 {%s}，延时 %dms，字号 %s，第 %s 行", r.Name, strings.Join(values, ", "), delayMS, font, line)
	if attached {
		summary += "，自动接在 OLED 显示之后"
	}
	return true, r.ID, summary, nil
}

func aiExecuteSingleAction(p *Project, a aiChatAction, confirmed bool) (changed, replaced bool, routineID, summary string, err error) {
	typ := aiChatActionType(a)
	if aiIsHighRiskAction(a) && !confirmed {
		return false, false, "", "", fmt.Errorf("高危动作 %s 需要手动点击确认后执行", typ)
	}
	switch typ {
	case "replace_project":
		return aiExecuteReplaceProject(p, a)
	case "switch_chip":
		chipName := strings.TrimSpace(firstAnyString(map[string]any(a), "chip", "chipName", "chip_name", "model"))
		chip := lookupChip(chipName)
		if chip == nil {
			return false, false, "", "", fmt.Errorf("芯片库中找不到型号 %s", chipName)
		}
		old := p.Chip
		p.Chip = chip.Name
		p.Name = strings.ToLower(strings.ReplaceAll(chip.Name, "+", "_")) + "_project"
		p.Settings = DefaultProjectSettings(chip.Name)
		return true, false, p.MainRoutine, fmt.Sprintf("切换芯片 %s → %s", old, chip.Name), nil
	case "add_blocks":
		c, rid, sum, _, e := aiExecuteAddBlocks(p, a, confirmed)
		return c, false, rid, sum, e
	case "update_block":
		c, rid, sum, e := aiExecuteUpdateBlock(p, a)
		return c, false, rid, sum, e
	case "delete_blocks":
		c, rid, sum, e := aiActionDeleteBlocks(p, a)
		return c, false, rid, sum, e
	case "add_routine":
		c, rid, sum, e := aiExecuteAddRoutine(p, a)
		return c, false, rid, sum, e
	case "create_loop_display":
		c, rid, sum, e := aiExecuteCreateLoopDisplay(p, a)
		return c, false, rid, sum, e
	case "delete_routine":
		c, rid, sum, e := aiActionDeleteRoutine(p, a)
		return c, false, rid, sum, e
	case "layout":
		r := aiActionRoutine(p, a)
		if r == nil {
			return false, false, "", "", fmt.Errorf("找不到要整理布局的子程序")
		}
		p.AutoLayout(r)
		return true, false, r.ID, "自动整理布局：" + r.Name, nil
	case "update_project_meta":
		if n := strings.TrimSpace(firstAnyString(map[string]any(a), "name", "projectName", "project_name")); n != "" {
			p.Name = n
		}
		if d := strings.TrimSpace(firstAnyString(map[string]any(a), "description", "desc")); d != "" {
			p.Description = d
		}
		return true, false, p.MainRoutine, "更新工程名称/描述", nil
	default:
		return false, false, "", "", fmt.Errorf("未知动作类型：%s", typ)
	}
}

func aiDescribeActions(actions []aiChatAction) string {
	parts := []string{}
	for _, a := range actions {
		t := aiChatActionType(a)
		switch t {
		case "replace_project":
			chip := strings.TrimSpace(firstAnyString(map[string]any(a), "chip", "chipName", "chip_name", "mcu"))
			name := strings.TrimSpace(firstAnyString(map[string]any(a), "name", "projectName"))
			if name == "" {
				name = "新工程"
			}
			parts = append(parts, fmt.Sprintf("替换当前工程为「%s」（芯片 %s）", name, firstNonEmpty(chip, "未指定")))
		case "switch_chip":
			parts = append(parts, "切换芯片为 "+strings.TrimSpace(firstAnyString(map[string]any(a), "chip", "chipName", "model")))
		case "delete_blocks":
			ids := aiActionStringSlice(a, "blockIds", "block_ids", "ids")
			parts = append(parts, fmt.Sprintf("删除 %d 个积木（%s）", len(ids), strings.Join(ids, ", ")))
		case "delete_routine":
			name := firstNonEmpty(strings.TrimSpace(firstAnyString(map[string]any(a), "routineName", "routine_name", "name")), strings.TrimSpace(firstAnyString(map[string]any(a), "routineId", "routine_id", "id")))
			parts = append(parts, "删除子程序 "+name)
		case "add_blocks":
			parts = append(parts, "添加积木")
		case "update_block":
			parts = append(parts, "修改积木 "+firstAnyString(map[string]any(a), "blockId", "block_id", "id"))
		case "add_routine":
			parts = append(parts, "创建子程序 "+firstAnyString(map[string]any(a), "name", "routineName"))
		case "create_loop_display":
			parts = append(parts, "创建 loop_display_numbers 轮播子程序")
		case "layout":
			parts = append(parts, "自动整理布局")
		default:
			if t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, "；")
}

func aiValidateConfirmedActions(p *Project, actions []aiChatAction) error {
	for _, a := range actions {
		typ := aiChatActionType(a)
		switch typ {
		case "replace_project":
			spec := map[string]any(a)
			if nested, ok := a["project"].(map[string]any); ok {
				spec = nested
			}
			chipName := strings.TrimSpace(firstAnyString(spec, "chip", "chipName", "chip_name", "mcu", "target"))
			if chipName != "" && lookupChip(chipName) == nil {
				return fmt.Errorf("芯片库中找不到型号 %s", chipName)
			}
		case "switch_chip":
			chipName := strings.TrimSpace(firstAnyString(map[string]any(a), "chip", "chipName", "chip_name", "model"))
			if lookupChip(chipName) == nil {
				return fmt.Errorf("芯片库中找不到型号 %s", chipName)
			}
		case "delete_routine":
			id := strings.TrimSpace(firstAnyString(map[string]any(a), "routineId", "routine_id", "id"))
			name := strings.TrimSpace(firstAnyString(map[string]any(a), "routineName", "routine_name", "name"))
			r := p.RoutineByID(id)
			if r == nil && name != "" {
				r = p.RoutineByName(name)
			}
			if r == nil {
				return fmt.Errorf("找不到要删除的子程序")
			}
		}
	}
	return nil
}

func aiActionsHaveReplaceProject(actions []aiChatAction) bool {
	for _, a := range actions {
		if aiChatActionType(a) == "replace_project" {
			return true
		}
	}
	return false
}

func aiBuildPendingProposal(p *Project, prop *aiChatProposal, meta AIChatMeta) (*AIChatPendingOp, *AIChatCard) {
	if prop == nil || len(prop.Actions) == 0 {
		return nil, nil
	}
	hasReplace := aiActionsHaveReplaceProject(prop.Actions)
	title := strings.TrimSpace(prop.Title)
	if title == "" {
		title = "高危操作确认"
	}
	if title == "高危操作确认" {
		if hasReplace {
			title = "确认重建工程"
		} else {
			title = "确认执行：" + truncateText(aiDescribeActions(prop.Actions), 46)
		}
	}
	summary := strings.TrimSpace(prop.Summary)
	if summary == "" {
		summary = "AI 准备执行以下操作：\n- " + strings.Join(strings.Split(aiDescribeActions(prop.Actions), "；"), "\n- ")
	}
	if meta.ProjectDirty {
		summary += "\n⚠ 当前工程有未保存修改，建议先点击「立即保存当前工程」再确认。"
	}
	if hasReplace {
		summary += "\n替换前会自动保留当前工程快照（可在操作历史中恢复）。"
	}
	confirmLabel := strings.TrimSpace(prop.ConfirmLabel)
	if confirmLabel == "" {
		if hasReplace {
			confirmLabel = "确认替换"
		} else {
			confirmLabel = "确认执行"
		}
	}
	cardTitle := "高危操作确认（需要手动点击）"
	if hasReplace {
		cardTitle = "确认重建工程（需要手动点击）"
	}
	op := &AIChatPendingOp{
		ID:           fmt.Sprintf("op-%d", len(p.AIChat)+1),
		Kind:         "llm_actions",
		Title:        title,
		Summary:      summary,
		ConfirmLabel: confirmLabel,
		Actions:      make([]map[string]any, 0, len(prop.Actions)),
	}
	for _, a := range prop.Actions {
		op.Actions = append(op.Actions, map[string]any(a))
	}
	flow := aiEnsureFlow(p)
	flow.Stage = "confirm"
	flow.Pending = op
	flow.Intent = "llm_proposal"
	options := []AIChatOption{{Label: confirmLabel, Value: "__confirm__"}}
	options = append(options,
		AIChatOption{Label: "立即保存当前工程", Value: "__save__"},
		AIChatOption{Label: "取消", Value: "__cancel__"},
	)
	card := &AIChatCard{
		ID:      "confirm-" + op.ID,
		Title:   cardTitle,
		Prompt:  summary + "\n\n直接输入文字不会执行；请点击下方按钮确认。",
		Options: options,
	}
	return op, card
}

func AIChatApplyCompletion(p *Project, raw string, meta AIChatMeta) AIChatResult {
	if p == nil {
		return AIChatResult{Reply: "当前没有打开的工程。"}
	}
	if aiChatCompletionIsDeadEnd(raw) {
		if fb, ok := aiChatLocalFallbackResult(p, meta, raw); ok {
			return fb
		}
	}
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		reply := strings.TrimSpace(raw)
		if reply == "" {
			reply = "AI 返回了空内容，请重试。"
		}
		return aiChatFinalize(p, reply, nil, "text", AIChatResult{})
	}
	reply := strings.TrimSpace(resp.Reply)
	card := resp.Card
	actions := append([]aiChatAction(nil), resp.Actions...)
	proposal := resp.Proposal

	// The model sometimes ends the clarification flow with prose such as
	// "请选择操作方式" and omits both options and the replace_project proposal.
	// When the confirmed OLED requirements are already in the transcript, build
	// the real proposal so the user gets a working manual confirmation card.
	if card == nil && proposal == nil && len(actions) == 0 && aiReplyRequestsRebuildConfirmation(reply) {
		if rr, ok := aiChatGenericRebuildProposalResult(p, meta); ok {
			return rr
		}
	}

	// Safety net: if the model returned plain prose claiming a pending
	// confirmation but no structured card/proposal, never leave the user
	// without clickable controls. Offer a deterministic regenerate card.
	if card == nil && proposal == nil && len(actions) == 0 && aiReplyClaimsPendingConfirmation(reply) {
		cleaned := aiStripPendingConfirmationClaim(reply)
		note := "上一条方案只包含文字“待确认操作”，没有返回可执行的积木数据和确认卡片，所以系统没有执行任何操作。请点击下方「重新生成可执行方案」，让 AI 返回带可点击确认卡片的完整方案。"
		if cleaned != "" {
			note = cleaned + "\n\n" + note
		}
		recoveryCard := &AIChatCard{
			Title:       "方案缺少可执行数据",
			Prompt:      "未生成确认卡片，当前工程没有改动。点击下方按钮重新生成带真实积木的工程方案。",
			Options:     []AIChatOption{{Label: "重新生成可执行方案", Value: "重新生成可执行方案"}, {Label: "取消", Value: "__cancel__"}},
			AllowInput:  true,
			Placeholder: "或直接说明需要调整的内容",
		}
		return aiChatFinalize(p, note, recoveryCard, "card", AIChatResult{Reply: note, Card: recoveryCard, NeedsSave: meta.ProjectDirty})
	}

	// High-risk actions in actions are always moved to a proposal; the model
	// can never bypass the manual confirmation gate.
	if proposal == nil {
		var low, high []aiChatAction
		for _, a := range actions {
			if aiIsHighRiskAction(a) {
				high = append(high, a)
			} else {
				low = append(low, a)
			}
		}
		if len(high) > 0 {
			confirmLabel := "确认执行"
			if aiActionsHaveReplaceProject(high) {
				confirmLabel = "确认替换"
			}
			proposal = &aiChatProposal{
				Title:        "高危操作确认",
				Summary:      "AI 准备执行以下操作：\n- " + strings.Join(strings.Split(aiDescribeActions(high), "；"), "\n- "),
				ConfirmLabel: confirmLabel,
				Actions:      high,
			}
			actions = low
		}
	} else {
		// Proposal actions are gated; also still execute any explicit low-risk
		// actions only if they are not duplicated in the proposal.
		propSet := map[string]bool{}
		for _, a := range proposal.Actions {
			propSet[aiActionSignature(a)] = true
		}
		filtered := actions[:0]
		for _, a := range actions {
			if propSet[aiActionSignature(a)] {
				continue
			}
			if aiIsHighRiskAction(a) {
				proposal.Actions = append(proposal.Actions, a)
				continue
			}
			filtered = append(filtered, a)
		}
		actions = filtered
	}

	var warnings []string
	changed := false
	replaced := false
	routineID := ""
	historyID := ""
	summaries := []string{}
	lastUserText := aiChatLastUserText(p)
	_, _, pinRequested := aiExtractI2CPinChange(lastUserText)
	pinApplied := false
	pinSummary := ""
	var pinErr error
	if len(actions) > 0 || pinRequested {
		SyncProjectHistory(p)
	}
	if len(actions) > 0 {
		for _, a := range actions {
			c, rep, rid, sum, err := aiExecuteSingleAction(p, a, false)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s：%v", firstNonEmpty(aiChatActionType(a), "动作"), err))
				continue
			}
			if c {
				changed = true
				if rep {
					replaced = true
				}
				if rid != "" {
					routineID = rid
				}
				if sum != "" {
					summaries = append(summaries, sum)
				}
			}
		}
	}
	if pinRequested {
		pinApplied, pinSummary, pinErr = aiApplyI2CPinChange(p, lastUserText)
		if pinErr != nil {
			warnings = append(warnings, "修改引脚失败："+pinErr.Error())
		} else if pinApplied {
			changed = true
			summaries = append(summaries, pinSummary)
		}
	}
	if changed {
		label := "AI 助手：" + truncateText(strings.Join(summaries, "；"), 52)
		if label == "AI 助手：" {
			label = "AI 助手修改工程"
		}
		historyID = RecordHistoryNode(p, "ai", label, strings.Join(summaries, "\n"))
	}

	if pinRequested {
		if pinErr != nil && !changed && aiReplyClaimsActualModification(reply) {
			reply = "未能修改引脚：" + pinErr.Error() + "。"
		}
		if pinApplied {
			scl, sda, _ := aiExtractI2CPinChange(lastUserText)
			up := strings.ToUpper(reply)
			if !strings.Contains(up, strings.ToUpper(scl)) || !strings.Contains(up, strings.ToUpper(sda)) {
				if strings.TrimSpace(reply) == "" {
					reply = "已修改：" + pinSummary + "。"
				} else {
					reply += "\n\n已修改：" + pinSummary + "。"
				}
			}
		}
	}
	if reply == "" {
		if len(summaries) > 0 {
			reply = "已完成：" + strings.Join(summaries, "；") + "。"
		} else if len(warnings) > 0 {
			reply = "操作没有完成：" + strings.Join(warnings, "；")
		} else {
			reply = "好的。"
		}
	}
	if !changed && proposal == nil && len(actions) == 0 && aiReplyClaimsActualModification(reply) {
		warnings = append(warnings, "没有执行任何工程修改动作，当前工程保持不变")
	}
	if proposal != nil {
		if err := aiValidateConfirmedActions(p, proposal.Actions); err != nil {
			warnings = append(warnings, err.Error())
			proposal = nil
		} else {
			op, confCard := aiBuildPendingProposal(p, proposal, meta)
			if op != nil {
				if aiReplyIsBareAck(reply) || strings.TrimSpace(reply) == "" {
					reply = "已生成待确认方案「" + op.Title + "」，请点击下方卡片按钮确认后执行。"
				}
				if meta.ProjectDirty && !strings.Contains(reply, "未保存") {
					reply += "\n\n⚠ 当前工程有未保存修改，建议先保存再确认执行。"
				}
				// Keep a preview of the actions in reply for readability.
				reply += "\n\n待确认操作：" + op.Title
				card = confCard
			}
		}
	}
	if len(warnings) > 0 {
		reply += "\n\n⚠ " + strings.Join(warnings, "；")
	}
	res := AIChatResult{
		ProjectChanged: changed,
		Replaced:       replaced,
		RoutineID:      routineID,
		HistoryNodeID:  historyID,
		Summary:        firstLine(reply),
		NeedsSave:      meta.ProjectDirty,
	}
	if changed && len(summaries) > 0 {
		res.Summary = truncateText(strings.Join(summaries, "；"), 80)
	}
	return aiChatFinalize(p, reply, card, "", res)
}

func aiActionSignature(a aiChatAction) string {
	raw, err := json.Marshal(map[string]any(a))
	if err != nil {
		return aiChatActionType(a)
	}
	return string(raw)
}

func AIChatApplyCompletionError(p *Project, err error, meta AIChatMeta) AIChatResult {
	msg := "AI 请求失败"
	if err != nil {
		msg = err.Error()
	}
	if strings.Contains(msg, "API Key") || strings.Contains(msg, "未配置") {
		reply := "尚未配置 AI API Key，无法调用真实大模型。请点击右上角或 AI 面板里的「AI 设置」填写接口地址、模型和 API Key 后再发送。"
		return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply, NeedsSave: meta.ProjectDirty, NeedsAISettings: true})
	}
	reply := "AI 请求失败：" + msg
	if !strings.Contains(msg, "aiDebug") {
		reply += "\n\n本次 AI 请求的原始返回、HTTP 状态与代理尝试已记录到工程 aiDebug 字段，保存工程后可查看或发给开发者分析。"
	}
	return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply, NeedsSave: meta.ProjectDirty})
}

// ---- Pending high-risk confirmation interception ----

func AIChatHandlePendingText(p *Project, text string, meta AIChatMeta) (AIChatResult, bool) {
	if p == nil || p.AIChatFlow == nil || p.AIChatFlow.Stage != "confirm" || p.AIChatFlow.Pending == nil {
		return AIChatResult{}, false
	}
	flow := p.AIChatFlow
	low := strings.ToLower(strings.TrimSpace(text))
	if aiContainsAny(low, "取消", "算了", "不生成", "不要生成", "放弃", "不用了") {
		aiClearFlow(p)
		reply := "已取消本次操作，当前工程没有改动。"
		return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply}), true
	}
	if strings.Contains(low, "保存") && !strings.Contains(low, "不保存") {
		reply := "请先保存当前工程，然后点击下方卡片里的确认按钮继续。"
		card := aiReconfirmCard(flow.Pending)
		return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, NeedsSave: true, RequestSave: true, Card: card}), true
	}
	if strings.Contains(low, "预览") {
		if res, ok := aiChatPreviewPendingOp(p, meta); ok {
			return res, true
		}
	}
	trimmed := strings.Trim(low, "!！。.，, ")
	if trimmed == "确认" || trimmed == "确定" || trimmed == "执行" || trimmed == "确认执行" || trimmed == "确认生成" || trimmed == "确认生成工程" || trimmed == "确认替换" || trimmed == "开始生成" || trimmed == "生成工程" || strings.HasPrefix(trimmed, "确认") || strings.HasPrefix(trimmed, "确定") || aiIsAffirmativeReply(text) {
		reply := "这是高危操作，需要你手动点击下方卡片里的确认按钮后才会执行，直接输入文字不会生效。"
		card := aiReconfirmCard(flow.Pending)
		return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, NeedsSave: true, Card: card}), true
	}
	// A different request cancels the pending operation and continues normally.
	aiClearFlow(p)
	return AIChatResult{}, false
}

// aiChatPreviewPendingOp previews a pending high-risk replace without touching
// the real project: it executes the actions on a clone, generates files, and
// shows chip/pin/file summary. The pending operation stays active.
func aiChatPreviewPendingOp(p *Project, meta AIChatMeta) (AIChatResult, bool) {
	if p == nil || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		return AIChatResult{}, false
	}
	op := p.AIChatFlow.Pending
	clone, err := projectFromJSON(ProjectContentSnapshot(p))
	if clone == nil || err != nil {
		reply := "无法创建预览副本，请取消后重试。"
		card := aiReconfirmCard(op)
		return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, Card: card, NeedsSave: meta.ProjectDirty}), true
	}
	var warnings []string
	if op.Kind == "llm_actions" {
		for _, m := range op.Actions {
			a := aiChatAction(m)
			if _, _, _, _, err := aiExecuteSingleAction(clone, a, true); err != nil {
				warnings = append(warnings, err.Error())
			}
		}
	}
	built := previewProjectInMemory(clone)
	if built == nil {
		built = &GeneratedProject{}
	}
	blocks, edges := 0, 0
	if clone.Main() != nil {
		blocks = len(clone.Main().Blocks)
		edges = len(clone.Main().Edges)
	}
	lines := []string{
		"预览（尚未修改当前工程）",
		"",
		"芯片：" + clone.Chip,
		"工程名：" + clone.Name,
		fmt.Sprintf("积木：%d 块 / 连线：%d 条", blocks, edges),
		aiProjectPinSummary(clone, 16),
	}
	paths := make([]string, 0, len(built.Files))
	for _, f := range built.Files {
		if strings.TrimSpace(f.Path) != "" {
			paths = append(paths, f.Path)
		}
	}
	sort.Strings(paths)
	if len(paths) > 0 {
		lines = append(lines, "生成文件（"+fmt.Sprintf("%d 个", len(paths))+"）：")
		limit := len(paths)
		if limit > 24 {
			limit = 24
		}
		for _, path := range paths[:limit] {
			lines = append(lines, "  - "+path)
		}
		if len(paths) > limit {
			lines = append(lines, fmt.Sprintf("  … 其余 %d 个文件", len(paths)-limit))
		}
	}
	if len(built.Warnings) > 0 {
		lines = append(lines, "⚠ "+strings.Join(built.Warnings, "；"))
	}
	if len(warnings) > 0 {
		lines = append(lines, "⚠ 预览动作问题："+strings.Join(warnings, "；"))
	}
	lines = append(lines, "", "确认无误后点击「确认替换」才会真正修改当前工程；点击「取消」放弃。")
	reply := strings.Join(lines, "\n")
	card := aiReconfirmCard(op)
	return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, Card: card, NeedsSave: meta.ProjectDirty}), true
}

// AIChatConfirmPending executes a high-risk operation after the user clicked
// the confirmation button. It never gets called from free-text input.
func aiExecutePendingOp(p *Project) AIChatResult {
	flow := p.AIChatFlow
	if flow == nil || flow.Pending == nil {
		return AIChatResult{Reply: "当前没有待确认的操作。"}
	}
	op := flow.Pending
	if op.Kind != "llm_actions" {
		return aiExecutePending(p)
	}
	actions := make([]aiChatAction, 0, len(op.Actions))
	for _, m := range op.Actions {
		actions = append(actions, aiChatAction(m))
	}
	if len(actions) == 0 {
		return AIChatResult{Reply: "待确认的操作内容为空，已取消。"}
	}
	SyncProjectHistory(p)
	backupID := ""
	if p.History != nil {
		backupID = p.History.Current
	}
	changed := false
	replaced := false
	routineID := ""
	summaries := []string{}
	var warnings []string
	for _, a := range actions {
		c, rep, rid, sum, err := aiExecuteSingleAction(p, a, true)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		if c {
			changed = true
			if rep {
				replaced = true
			}
			if rid != "" {
				routineID = rid
			}
			if sum != "" {
				summaries = append(summaries, sum)
			}
		}
	}
	hid := ""
	if changed {
		hid = RecordHistoryNode(p, "ai", "AI 助手："+truncateText(strings.Join(summaries, "；"), 52), strings.Join(summaries, "\n"))
	}
	reply := "已执行：" + strings.Join(summaries, "；") + "。"
	if replaced && backupID != "" {
		reply += "\n已自动保留替换前快照（操作历史节点 " + backupID + "），可在「操作历史」中恢复。"
	}
	if len(warnings) > 0 {
		if len(summaries) == 0 {
			reply = "操作没有完成：" + strings.Join(warnings, "；")
		} else {
			reply += "\n⚠ " + strings.Join(warnings, "；")
		}
	}
	if len(summaries) == 0 && len(warnings) == 0 {
		reply = "操作完成。"
	}
	return AIChatResult{Reply: reply, ProjectChanged: changed, Replaced: replaced, RoutineID: routineID, HistoryNodeID: hid, Summary: reply}
}

// ---- Public synchronous entry points ----

func AIChatSendWithLLM(ctx context.Context, p *Project, text string, cfg AIConfig, meta AIChatMeta, complete aiChatCompletionFunc) AIChatResult {
	if p == nil {
		return AIChatResult{Reply: "当前没有打开的工程。"}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return AIChatResult{}
	}
	aiAppendMessage(p, "user", text, "text", nil)
	if res, ok := aiChatPreflightSend(p, text, meta); ok {
		return res
	}
	if complete == nil {
		complete = aiChatDefaultCompletion
	}
	cfg = NormalizeAIConfig(cfg)
	if aiNeedsAPIKey(cfg) {
		return AIChatApplyCompletionError(p, errors.New("未配置 AI API Key"), meta)
	}
	msgs := AIChatBuildRequestMessages(p, meta)
	rec := newAIDebugRecorder("send", text, cfg)
	tracked := rec.wrap(complete)
	raw, err := tracked(ctx, cfg, msgs)
	if err != nil {
		res := AIChatApplyCompletionError(p, err, meta)
		rec.finish(p, res, err)
		return res
	}
	raw = aiChatCompletionWithRepair(ctx, cfg, msgs, raw, tracked)
	res := AIChatApplyCompletion(p, raw, meta)
	rec.finish(p, res, nil)
	return res
}

func AIChatChooseWithLLM(ctx context.Context, p *Project, value string, cfg AIConfig, meta AIChatMeta, complete aiChatCompletionFunc) AIChatResult {
	if p == nil {
		return AIChatResult{}
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return AIChatResult{}
	}
	label := aiChatLatestCardLabel(p, value)
	content := "点击：" + label
	if value != label && !strings.HasPrefix(value, "__") {
		content += "（" + value + "）"
	}
	aiAppendMessage(p, "user", content, "choice", nil)
	if res, ok := aiChatPreflightChoice(p, value, meta); ok {
		return res
	}
	if complete == nil {
		complete = aiChatDefaultCompletion
	}
	cfg = NormalizeAIConfig(cfg)
	if aiNeedsAPIKey(cfg) {
		return AIChatApplyCompletionError(p, errors.New("未配置 AI API Key"), meta)
	}
	msgs := AIChatBuildRequestMessages(p, meta)
	rec := newAIDebugRecorder("choose", content, cfg)
	tracked := rec.wrap(complete)
	raw, err := tracked(ctx, cfg, msgs)
	if err != nil {
		res := AIChatApplyCompletionError(p, err, meta)
		rec.finish(p, res, err)
		return res
	}
	raw = aiChatCompletionWithRepair(ctx, cfg, msgs, raw, tracked)
	res := AIChatApplyCompletion(p, raw, meta)
	rec.finish(p, res, nil)
	return res
}

// aiChatHandleSpecialChoice handles card clicks that must not reach the LLM:
// manual confirmation, save-before-confirm, cancel, and re-prompting while a
// confirmation card is still active. It assumes the user choice message has
// already been appended to the transcript.
func aiChatHandleSpecialChoice(p *Project, value string, meta AIChatMeta) (AIChatResult, bool) {
	flow := aiEnsureFlow(p)
	if strings.HasPrefix(value, "__template__:") {
		id := strings.TrimPrefix(value, "__template__:")
		if tpl := TemplateByID(id); tpl != nil {
			return aiChatTemplateProposalResult(p, meta, tpl), true
		}
		if !templateCatalogAvailable() {
			if isBrowserRuntime() {
				requestLazyAsset(lazyAssetKindProjectTemplates, nil)
			}
			reply := "预设模板目录正在加载，请稍后重试。"
			return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply}), true
		}
		reply := "找不到所选模板，请重新选择。"
		return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply}), true
	}
	switch value {
	case "__cancel__":
		aiClearFlow(p)
		reply := "已取消本次操作，当前工程没有改动。"
		return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply}), true
	case "__save__":
		reply := "请先保存当前工程；保存完成后，再点击卡片中的确认按钮继续。"
		card := aiReconfirmCard(flow.Pending)
		return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, NeedsSave: true, RequestSave: true, Card: card}), true
	case "__preview__":
		if flow.Pending == nil {
			reply := "当前没有可预览的待确认方案。"
			return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply}), true
		}
		if res, ok := aiChatPreviewPendingOp(p, meta); ok {
			return res, true
		}
		reply := "当前方案无法预览，请取消后重试。"
		card := aiReconfirmCard(flow.Pending)
		return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, Card: card, NeedsSave: meta.ProjectDirty}), true
	case "__confirm__":
		if flow.Pending == nil {
			reply := "当前没有待确认的操作。"
			return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply}), true
		}
		SyncProjectHistory(p)
		res := aiExecutePendingOp(p)
		aiClearFlow(p)
		return aiChatFinalize(p, res.Reply, nil, "action", res), true
	}
	if flow.Stage == "confirm" {
		reply := "请点击卡片上的确认、保存或取消按钮。"
		card := aiReconfirmCard(flow.Pending)
		return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, NeedsSave: true, Card: card}), true
	}
	return AIChatResult{}, false
}

// AIChatSend is the synchronous public entry point (used by tests and
// non-UI callers). The UI layer runs the network request asynchronously.
func AIChatSend(p *Project, text string) AIChatResult {
	return AIChatSendWithLLM(context.Background(), p, text, LoadAIConfig(), AIChatMeta{}, aiChatDefaultCompletion)
}

func AIChatChoose(p *Project, value string) AIChatResult {
	return AIChatChooseWithLLM(context.Background(), p, value, LoadAIConfig(), AIChatMeta{}, aiChatDefaultCompletion)
}

// aiChatSortCandidates is a helper for deterministic candidate presentation.
func aiChatSortCandidates(list []*ChipSpec) {
	sort.SliceStable(list, func(i, j int) bool {
		return aiChipPriority(list[i].Name) < aiChipPriority(list[j].Name)
	})
}
