package app

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloudAnnouncementForceFrequencyAckKeys(t *testing.T) {
	origVersion := appVersion
	appVersion = "1.2.3"
	t.Cleanup(func() { appVersion = origVersion })

	base := CloudAnnouncement{ID: "ann_1", UpdatedAt: "2026-12-30T00:00:00Z"}

	every := base
	every.ForceFrequency = ""
	if got := cloudForceFrequency(every); got != "every_launch" {
		t.Fatalf("default frequency = %q, want every_launch", got)
	}
	if got := cloudAnnouncementForceAckKey(every); got != "" {
		t.Fatalf("every_launch should not persist ack key, got %q", got)
	}

	perVersion := base
	perVersion.ForceFrequency = "per_version"
	keyV1 := cloudAnnouncementForceAckKey(perVersion)
	if !strings.Contains(keyV1, "force-version|") || !strings.Contains(keyV1, "|v1.2.3") {
		t.Fatalf("per_version key = %q", keyV1)
	}
	appVersion = "1.2.4"
	keyV2 := cloudAnnouncementForceAckKey(perVersion)
	if keyV1 == keyV2 {
		t.Fatalf("per_version key must change with app version: %q", keyV1)
	}

	daily := base
	daily.ForceFrequency = "daily"
	keyDay := cloudAnnouncementForceAckKey(daily)
	if !strings.Contains(keyDay, "force-daily|") || !strings.Contains(keyDay, "|20") {
		t.Fatalf("daily key = %q", keyDay)
	}
}

func TestSHA256FileHexMatchesDigest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "installer.exe")
	payload := []byte("tilemcu-installer-bytes")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	sum := sha256.Sum256(payload)
	want := hex.EncodeToString(sum[:])
	got, err := sha256FileHex(path)
	if err != nil {
		t.Fatalf("sha256FileHex: %v", err)
	}
	if got != want {
		t.Fatalf("sha256 = %q, want %q", got, want)
	}
}
