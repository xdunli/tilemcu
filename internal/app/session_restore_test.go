package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLastSessionRestoresLastOpenProject(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "last_open.tilemcu")
	p := NewProject("last_open_project", "STM32F103C8T6")
	p.AddBlock(p.Main(), "flow.delay", 20, 20)
	if _, _, err := SaveProjectFile(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}

	a := newApp()
	a.dismissModeHint()
	a.adoptProject(p, path, "已打开工程", 1)
	if _, err := os.Stat(lastSessionFile()); err != nil {
		t.Fatalf("last session record was not written: %v", err)
	}

	b := newApp()
	b.dismissModeHint()
	if b.proj.Name == "last_open_project" {
		t.Fatal("newApp should not auto-open the session before restoreStartupSession is called")
	}
	if !b.restoreStartupSession() {
		t.Fatal("restoreStartupSession did not restore the previous project")
	}
	if b.proj.Name != "last_open_project" {
		t.Fatalf("restored project name = %q, want last_open_project", b.proj.Name)
	}
	if b.projectPath != path {
		t.Fatalf("restored project path = %q, want %q", b.projectPath, path)
	}
	if b.projectDirty {
		t.Fatal("restored on-disk project should start clean")
	}
	if len(b.proj.Main().Blocks) != len(p.Main().Blocks) {
		t.Fatalf("restored blocks = %d, want %d", len(b.proj.Main().Blocks), len(p.Main().Blocks))
	}
	if !strings.Contains(b.status, "已自动恢复上次未关闭的工程") {
		t.Fatalf("unexpected restore status: %q", b.status)
	}
	if !strings.Contains(b.pendingToast, "已恢复上次未关闭的工程") {
		t.Fatalf("unexpected restore toast: %q", b.pendingToast)
	}
}

func TestSaveProjectToRemembersLastSession(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "saved_session.tilemcu")
	a := newApp()
	a.dismissModeHint()
	a.proj = NewProject("saved_session_project", "STM32F103C8T6")
	a.curRoutineID = a.proj.MainRoutine
	a.projectPath = ""
	if !a.saveProjectTo(path) {
		t.Fatal("saveProjectTo failed")
	}
	b := newApp()
	b.dismissModeHint()
	if !b.restoreStartupSession() {
		t.Fatal("saved project was not restored on next startup")
	}
	if b.proj.Name != "saved_session_project" || b.projectPath != path {
		t.Fatalf("restored %q at %q, want saved_session_project at %q", b.proj.Name, b.projectPath, path)
	}
}

func TestNewUnsavedProjectClearsLastSessionButCrashDraftWins(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "old.tilemcu")
	p := NewProject("old_project", "STM32F103C8T6")
	if _, _, err := SaveProjectFile(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	a := newApp()
	a.dismissModeHint()
	a.adoptProject(p, path, "opened", 1)

	// Starting a fresh unsaved project should clear the last-session pointer.
	unsaved := NewProject("fresh_unsaved", "STM32F103C8T6")
	a.adoptProject(unsaved, "", "", 0)
	if _, err := os.Stat(lastSessionFile()); !os.IsNotExist(err) {
		t.Fatalf("unsaved new project should clear last session record, stat err=%v", err)
	}
	fresh := newApp()
	fresh.dismissModeHint()
	if fresh.restoreStartupSession() {
		t.Fatal("discarded unsaved project should not reopen the older project")
	}

	// A leftover autosave draft (crash recovery) must take priority over the
	// last-session file.
	if _, _, err := SaveProjectFile(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	a.adoptProject(p, path, "opened", 1)
	crashed := newApp()
	crashed.dismissModeHint()
	crashed.proj = NewProject("crash_draft_project", "STM32F103C8T6")
	crashed.proj.AddBlock(crashed.proj.Main(), "flow.delay", 10, 10)
	crashed.projectDirty = true
	if err := crashed.writeAutoSaveDraft(projectDigest(crashed.proj)); err != nil {
		t.Fatalf("write draft: %v", err)
	}
	recovered := newApp()
	recovered.dismissModeHint()
	if !recovered.recoveredDraftAtStartup {
		t.Fatal("newApp did not recover the autosave draft")
	}
	if recovered.restoreStartupSession() {
		t.Fatal("startup session restore must not replace a recovered autosave draft")
	}
	if recovered.proj.Name != "crash_draft_project" {
		t.Fatalf("recovered project = %q, want crash_draft_project", recovered.proj.Name)
	}
}

func TestMissingLastSessionFileFallsBackToDemo(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	missing := filepath.Join(t.TempDir(), "moved", "gone.tilemcu")
	if err := writeLastSessionFile(lastSessionRecord{
		Format:      lastSessionFormat,
		Version:     1,
		ProjectPath: missing,
		ProjectName: "gone",
	}); err != nil {
		t.Fatalf("write session: %v", err)
	}
	a := newApp()
	a.dismissModeHint()
	if a.restoreStartupSession() {
		t.Fatal("missing last project must not be reported as restored")
	}
	if !strings.Contains(a.status, "不存在或已移动") {
		t.Fatalf("missing project status not explained: %q", a.status)
	}
	if a.proj == nil || a.proj.Name == "gone" {
		t.Fatalf("fallback project should remain the demo, got %+v", a.proj)
	}
}
