package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// TemplateCategoryMine is the virtual template-library category that holds
// templates saved by the user from their own projects. It is intentionally
// kept outside TemplateCategoryOrder so the built-in preset catalogue stays
// deterministic for tests and lazy-loaded chunks.
const TemplateCategoryMine = "我的模板"

const (
	userTemplatesConfigName = "user_templates.json"
	maxUserTemplates        = 60
	maxUserTemplateName     = 48
	maxUserTemplateDesc     = 180
	maxUserTemplateBytes    = 3 << 20 // 3 MiB per snapshot, friendly to browser storage
)

// UserProjectTemplate is a reusable snapshot of a complete TileMCU project.
// Project is stored as a deep copy so using the template never mutates the
// saved snapshot.
type UserProjectTemplate struct {
	ID          string   `json:"id"`
	ShareCode   string   `json:"shareCode,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Chip        string   `json:"chip,omitempty"`
	CreatedAt   string   `json:"createdAt,omitempty"`
	UpdatedAt   string   `json:"updatedAt,omitempty"`
	Project     *Project `json:"project,omitempty"`
}

type userTemplateFile struct {
	Version   int                   `json:"version"`
	Templates []UserProjectTemplate `json:"templates"`
}

func userTemplatesPath() string {
	return filepath.Join(tileMCUConfigDir(), userTemplatesConfigName)
}

// LoadUserProjectTemplates reads the saved personal templates. Missing or
// corrupt files yield an empty list rather than an error so startup never
// fails because of a damaged preference file.
func LoadUserProjectTemplates() []UserProjectTemplate {
	var raw []byte
	if isBrowserRuntime() {
		b, ok := browserConfigGet(userTemplatesConfigName)
		if !ok {
			return nil
		}
		raw = b
	} else {
		var err error
		raw, err = os.ReadFile(userTemplatesPath())
		if err != nil {
			return nil
		}
	}
	var file userTemplateFile
	if err := json.Unmarshal(raw, &file); err != nil {
		var bare []UserProjectTemplate
		if json.Unmarshal(raw, &bare) != nil {
			return nil
		}
		file.Templates = bare
	}
	original := append([]UserProjectTemplate(nil), file.Templates...)
	list := sanitizeUserProjectTemplates(original)
	// Templates saved before share codes existed get a stable random code on
	// first load; persist it so the same template keeps the same link.
	if len(list) > 0 && userTemplateShareCodesChanged(original, list) {
		_ = writeUserTemplatesFile(list)
	}
	return list
}

func userTemplateShareCodesChanged(original, sanitized []UserProjectTemplate) bool {
	if len(original) != len(sanitized) {
		return true
	}
	for i := range sanitized {
		if original[i].ShareCode != sanitized[i].ShareCode {
			return true
		}
	}
	return false
}

// SaveUserProjectTemplates persists the complete personal template list.
func SaveUserProjectTemplates(list []UserProjectTemplate) error {
	list = sanitizeUserProjectTemplates(list)
	if len(list) > maxUserTemplates {
		list = list[:maxUserTemplates]
	}
	return writeUserTemplatesFile(list)
}

func writeUserTemplatesFile(list []UserProjectTemplate) error {
	raw, err := json.Marshal(userTemplateFile{Version: 1, Templates: list})
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserConfigSet(userTemplatesConfigName, raw)
	}
	path := userTemplatesPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func sanitizeUserTemplateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("请输入模板名称")
	}
	if utf8.RuneCountInString(name) > maxUserTemplateName {
		return "", fmt.Errorf("模板名称最多 %d 个字", maxUserTemplateName)
	}
	return name, nil
}

func sanitizeUserTemplateDesc(desc string) (string, error) {
	desc = strings.TrimSpace(desc)
	if utf8.RuneCountInString(desc) > maxUserTemplateDesc {
		return "", fmt.Errorf("模板说明最多 %d 个字", maxUserTemplateDesc)
	}
	return desc, nil
}

// sanitizeUserProjectTemplates drops unusable snapshots, trims metadata and
// repairs duplicate ids so hand-edited files can never break the picker.
func sanitizeUserProjectTemplates(list []UserProjectTemplate) []UserProjectTemplate {
	out := make([]UserProjectTemplate, 0, len(list))
	seen := map[string]bool{}
	usedShareCodes := map[string]bool{}
	for i := range list {
		u := list[i]
		name := strings.TrimSpace(u.Name)
		if name == "" || u.Project == nil {
			continue
		}
		if utf8.RuneCountInString(name) > maxUserTemplateName {
			name = string([]rune(name)[:maxUserTemplateName])
		}
		u.Name = name
		u.Description = strings.TrimSpace(u.Description)
		if utf8.RuneCountInString(u.Description) > maxUserTemplateDesc {
			u.Description = string([]rune(u.Description)[:maxUserTemplateDesc])
		}
		if u.ID == "" || seen[u.ID] {
			u.ID = nextUserTemplateID(out, seen)
		}
		seen[u.ID] = true
		if strings.TrimSpace(u.Chip) == "" {
			u.Chip = strings.TrimSpace(u.Project.Chip)
		}
		shareCode := normalizeTemplateShareCode(u.ShareCode)
		if !isUserTemplateShareCode(shareCode) || usedShareCodes[shareCode] {
			shareCode = generateUniqueUserTemplateShareCode(usedShareCodes)
		} else {
			usedShareCodes[shareCode] = true
		}
		u.ShareCode = shareCode
		out = append(out, u)
		if len(out) >= maxUserTemplates {
			break
		}
	}
	return out
}

func existingUserTemplateShareCodes(list []UserProjectTemplate) map[string]bool {
	used := make(map[string]bool, len(list))
	for _, u := range list {
		if code := normalizeTemplateShareCode(u.ShareCode); code != "" {
			used[code] = true
		}
	}
	return used
}

func nextUserTemplateID(existing []UserProjectTemplate, extra map[string]bool) string {
	maxSeq := 0
	check := func(id string) {
		if len(id) > 2 && strings.HasPrefix(id, "ut") {
			if v, err := strconv.Atoi(id[2:]); err == nil && v > maxSeq {
				maxSeq = v
			}
		}
	}
	for i := range existing {
		check(existing[i].ID)
	}
	for id := range extra {
		check(id)
	}
	return fmt.Sprintf("ut%d", maxSeq+1)
}

// cloneProjectForUserTemplate makes a full JSON-level copy (including imported
// source files) and strips transient project state that should not travel with
// a reusable template.
func cloneProjectForUserTemplate(p *Project) (*Project, error) {
	if p == nil {
		return nil, fmt.Errorf("当前没有可保存的工程")
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxUserTemplateBytes {
		return nil, fmt.Errorf("工程内容过大（%s），无法保存为模板", formatFileSize(int64(len(raw))))
	}
	cp, err := projectFromJSONPreserveChip(string(raw))
	if err != nil {
		return nil, err
	}
	cp.Name = strings.TrimSpace(p.Name)
	cp.ExportDir = ""
	cp.AIChat = nil
	cp.AIChatFlow = nil
	cp.AIDebug = nil
	cp.History = nil
	if strings.TrimSpace(cp.Chip) == "" {
		cp.Chip = DefaultChipName
	}
	return cp, nil
}

// userTemplateSummary describes a snapshot when the user did not provide a
// description, so cards never render as empty rows.
func userTemplateSummary(u UserProjectTemplate) string {
	if d := strings.TrimSpace(u.Description); d != "" {
		return d
	}
	if u.Project == nil {
		return "我的工程模板"
	}
	blocks := 0
	for _, r := range u.Project.Routines {
		if r != nil {
			blocks += len(r.Blocks)
		}
	}
	chip := strings.TrimSpace(u.Chip)
	if chip == "" {
		chip = strings.TrimSpace(u.Project.Chip)
	}
	if chip == "" {
		return fmt.Sprintf("%d 个子程序 · %d 个积木", len(u.Project.Routines), blocks)
	}
	return fmt.Sprintf("%s · %d 个子程序 · %d 个积木", chip, len(u.Project.Routines), blocks)
}

// SaveCurrentProjectAsUserTemplate clones the current project and stores it in
// the personal template library. Duplicate names are rejected case-insensitively.
func SaveCurrentProjectAsUserTemplate(p *Project, name, desc string) (UserProjectTemplate, []UserProjectTemplate, error) {
	name, err := sanitizeUserTemplateName(name)
	if err != nil {
		return UserProjectTemplate{}, nil, err
	}
	desc, err = sanitizeUserTemplateDesc(desc)
	if err != nil {
		return UserProjectTemplate{}, nil, err
	}
	list := LoadUserProjectTemplates()
	for _, existing := range list {
		if strings.EqualFold(strings.TrimSpace(existing.Name), name) {
			return UserProjectTemplate{}, list, fmt.Errorf("已存在同名模板「%s」，请换一个名称", name)
		}
	}
	if len(list) >= maxUserTemplates {
		return UserProjectTemplate{}, list, fmt.Errorf("我的模板已满（最多 %d 个）", maxUserTemplates)
	}
	cp, err := cloneProjectForUserTemplate(p)
	if err != nil {
		return UserProjectTemplate{}, list, err
	}
	cp.Name = name
	now := time.Now().Format("2006-01-02 15:04")
	u := UserProjectTemplate{
		ID:          nextUserTemplateID(list, nil),
		ShareCode:   generateUniqueUserTemplateShareCode(existingUserTemplateShareCodes(list)),
		Name:        name,
		Description: desc,
		Chip:        strings.TrimSpace(cp.Chip),
		CreatedAt:   now,
		UpdatedAt:   now,
		Project:     cp,
	}
	list = append(list, u)
	if err := SaveUserProjectTemplates(list); err != nil {
		return UserProjectTemplate{}, list[:len(list)-1], fmt.Errorf("保存模板失败：%w", err)
	}
	return u, list, nil
}

// UpdateUserProjectTemplateMeta renames a personal template or edits its
// description without touching the saved project snapshot.
func UpdateUserProjectTemplateMeta(id, name, desc string) (UserProjectTemplate, []UserProjectTemplate, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return UserProjectTemplate{}, nil, fmt.Errorf("模板不存在")
	}
	name, err := sanitizeUserTemplateName(name)
	if err != nil {
		return UserProjectTemplate{}, nil, err
	}
	desc, err = sanitizeUserTemplateDesc(desc)
	if err != nil {
		return UserProjectTemplate{}, nil, err
	}
	list := LoadUserProjectTemplates()
	for i := range list {
		if list[i].ID != id {
			continue
		}
		for j := range list {
			if j != i && strings.EqualFold(strings.TrimSpace(list[j].Name), name) {
				return UserProjectTemplate{}, list, fmt.Errorf("已存在同名模板「%s」，请换一个名称", name)
			}
		}
		list[i].Name = name
		list[i].Description = desc
		list[i].UpdatedAt = time.Now().Format("2006-01-02 15:04")
		if err := SaveUserProjectTemplates(list); err != nil {
			return UserProjectTemplate{}, list, fmt.Errorf("保存模板失败：%w", err)
		}
		return list[i], list, nil
	}
	return UserProjectTemplate{}, list, fmt.Errorf("模板不存在或已被删除")
}

// DeleteUserProjectTemplate removes one personal template and persists the list.
func DeleteUserProjectTemplate(id string) ([]UserProjectTemplate, error) {
	id = strings.TrimSpace(id)
	list := LoadUserProjectTemplates()
	out := make([]UserProjectTemplate, 0, len(list))
	removed := false
	for _, u := range list {
		if u.ID == id {
			removed = true
			continue
		}
		out = append(out, u)
	}
	if !removed {
		return list, fmt.Errorf("模板不存在或已被删除")
	}
	if err := SaveUserProjectTemplates(out); err != nil {
		return list, fmt.Errorf("删除模板失败：%w", err)
	}
	return sanitizeUserProjectTemplates(out), nil
}

// UserProjectTemplateToProjectTemplate adapts a personal snapshot to the
// generic ProjectTemplate shape consumed by the template picker and
// applyTemplate. Build always returns an independent deep copy.
func UserProjectTemplateToProjectTemplate(u UserProjectTemplate) ProjectTemplate {
	id := u.ID
	name := u.Name
	desc := userTemplateSummary(u)
	chip := strings.TrimSpace(u.Chip)
	if chip == "" && u.Project != nil {
		chip = strings.TrimSpace(u.Project.Chip)
	}
	base := u.Project
	if base != nil {
		if cloned, err := cloneProjectForUserTemplate(base); err == nil {
			base = cloned
		}
	}
	return ProjectTemplate{
		ID:          "user-" + id,
		Name:        name,
		Category:    TemplateCategoryMine,
		Badge:       "我的模板",
		Chip:        chip,
		Description: desc,
		ShareCode:   normalizeTemplateShareCode(u.ShareCode),
		Build: func() *Project {
			if base == nil {
				return nil
			}
			cp := base.DeepCopy()
			cp.Name = name
			if strings.TrimSpace(u.Description) != "" {
				cp.Description = u.Description
			}
			cp.ExportDir = ""
			cp.AIChat = nil
			cp.AIChatFlow = nil
			cp.AIDebug = nil
			cp.History = nil
			return cp
		},
	}
}

// UserTemplatesAsProjectTemplates converts all personal templates for the
// template picker.
func UserTemplatesAsProjectTemplates(list []UserProjectTemplate) []ProjectTemplate {
	out := make([]ProjectTemplate, 0, len(list))
	for _, u := range list {
		if u.Project == nil {
			continue
		}
		out = append(out, UserProjectTemplateToProjectTemplate(u))
	}
	return out
}

func ProjectTemplateIsUserTemplate(t ProjectTemplate) bool {
	return strings.HasPrefix(t.ID, "user-")
}

func UserTemplateIDFromTemplate(t ProjectTemplate) string {
	return strings.TrimPrefix(t.ID, "user-")
}
