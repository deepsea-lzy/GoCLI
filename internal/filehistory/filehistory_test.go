package filehistory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestTrackEditSnapshotAndRewind(t *testing.T) {
	base := t.TempDir()
	filePath := filepath.Join(base, "notes.txt")
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		t.Fatalf("abs path: %v", err)
	}
	writeTestFile(t, filePath, "v1")

	h := New(base, "session-1")
	if h.HasSnapshots() {
		t.Fatal("new history should not have snapshots")
	}

	h.TrackEdit(filePath)
	writeTestFile(t, filePath, "v2")
	h.MakeSnapshot(2, "first edit")

	snaps := h.GetSnapshots()
	if len(snaps) != 1 {
		t.Fatalf("snapshot count = %d, want 1", len(snaps))
	}
	if snaps[0].MessageIndex != 2 || snaps[0].UserText != "first edit" {
		t.Fatalf("unexpected snapshot metadata: %+v", snaps[0])
	}
	backup, ok := snaps[0].Backups[absPath]
	if !ok {
		t.Fatalf("backup for %s not found", absPath)
	}
	if backup.Version != 1 {
		t.Fatalf("backup version = %d, want 1", backup.Version)
	}
	backupData, err := os.ReadFile(backup.BackupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backupData) != "v1" {
		t.Fatalf("backup content = %q, want %q", string(backupData), "v1")
	}

	writeTestFile(t, filePath, "v3")
	h.TrackEdit(filePath)
	h.MakeSnapshot(3, "second edit")
	snaps = h.GetSnapshots()
	if len(snaps) != 2 {
		t.Fatalf("snapshot count = %d, want 2", len(snaps))
	}
	secondBackup := snaps[1].Backups[absPath]
	if secondBackup.Version != 2 {
		t.Fatalf("second backup version = %d, want 2", secondBackup.Version)
	}
	secondData, err := os.ReadFile(secondBackup.BackupPath)
	if err != nil {
		t.Fatalf("read second backup: %v", err)
	}
	if string(secondData) != "v3" {
		t.Fatalf("second backup content = %q, want %q", string(secondData), "v3")
	}

	writeTestFile(t, filePath, "v4")
	changed, err := h.Rewind(0)
	if err != nil {
		t.Fatalf("rewind: %v", err)
	}
	if len(changed) != 1 || changed[0] != absPath {
		t.Fatalf("changed files = %v, want [%s]", changed, absPath)
	}
	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("read restored file: %v", err)
	}
	if string(content) != "v1" {
		t.Fatalf("restored content = %q, want %q", string(content), "v1")
	}

	snaps = h.GetSnapshots()
	if len(snaps) != 1 || snaps[0].MessageIndex != 2 {
		t.Fatalf("snapshots after rewind = %+v, want only first snapshot", snaps)
	}
	snaps[0].UserText = "mutated"
	if h.GetSnapshots()[0].UserText != "first edit" {
		t.Fatal("GetSnapshots returned a slice backed by internal state")
	}

	h.TrackEdit(filePath)
	h.MakeSnapshot(4, "after rewind")
	snaps = h.GetSnapshots()
	if got := snaps[1].Backups[absPath].Version; got != 2 {
		t.Fatalf("backup version after rewind = %d, want 2", got)
	}
}

func TestRewindDeletesFileWhenBackupMissing(t *testing.T) {
	base := t.TempDir()
	filePath := filepath.Join(base, "notes.txt")
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		t.Fatalf("abs path: %v", err)
	}
	writeTestFile(t, filePath, "original")

	h := New(base, "session-delete")
	h.TrackEdit(filePath)
	h.MakeSnapshot(0, "snapshot")
	backupPath := h.GetSnapshots()[0].Backups[absPath].BackupPath
	if err := os.Remove(backupPath); err != nil {
		t.Fatalf("remove backup: %v", err)
	}
	writeTestFile(t, filePath, "modified")

	changed, err := h.Rewind(0)
	if err != nil {
		t.Fatalf("rewind: %v", err)
	}
	if len(changed) != 1 || changed[0] != absPath {
		t.Fatalf("changed files = %v, want [%s]", changed, absPath)
	}
	if _, err := os.Stat(filePath); err == nil {
		t.Fatal("expected file to be removed when backup is missing")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat file after rewind: %v", err)
	}
}

func TestRewindRejectsInvalidIndex(t *testing.T) {
	h := New(t.TempDir(), "session-invalid")
	h.MakeSnapshot(0, "snapshot")

	for _, index := range []int{-1, 1} {
		if _, err := h.Rewind(index); err == nil || !strings.Contains(err.Error(), "invalid snapshot index") {
			t.Fatalf("Rewind(%d) error = %v, want invalid snapshot index", index, err)
		}
	}
	if len(h.GetSnapshots()) != 1 {
		t.Fatalf("snapshot count = %d, want 1", len(h.GetSnapshots()))
	}
}

func TestMakeSnapshotTrimsOldest(t *testing.T) {
	h := New(t.TempDir(), "session-limit")
	for i := 0; i < maxSnapshots+1; i++ {
		h.MakeSnapshot(i, fmt.Sprintf("message-%d", i))
	}

	snaps := h.GetSnapshots()
	if len(snaps) != maxSnapshots {
		t.Fatalf("snapshot count = %d, want %d", len(snaps), maxSnapshots)
	}
	if snaps[0].MessageIndex != 1 {
		t.Fatalf("first message index = %d, want 1", snaps[0].MessageIndex)
	}
	if snaps[len(snaps)-1].MessageIndex != maxSnapshots {
		t.Fatalf("last message index = %d, want %d", snaps[len(snaps)-1].MessageIndex, maxSnapshots)
	}
}

func TestSaveWritesSnapshotsJSON(t *testing.T) {
	base := t.TempDir()
	filePath := filepath.Join(base, "notes.txt")
	writeTestFile(t, filePath, "before")

	h := New(base, "session-save")
	h.TrackEdit(filePath)
	writeTestFile(t, filePath, "after")
	h.MakeSnapshot(0, "saved edit")
	if err := h.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(base, ".gocli", "file-history", "session-save", "snapshots.json"))
	if err != nil {
		t.Fatalf("read snapshots.json: %v", err)
	}
	var saved []Snapshot
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("unmarshal snapshots.json: %v", err)
	}
	if len(saved) != 1 || saved[0].UserText != "saved edit" {
		t.Fatalf("saved snapshots = %+v, want one snapshot", saved)
	}
}
