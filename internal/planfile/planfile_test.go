package planfile

import (
	"path/filepath"
	"regexp"
	"testing"
)

func TestPlanLifecycle(t *testing.T) {
	ResetPlanPath()
	t.Cleanup(ResetPlanPath)
	workDir := t.TempDir()

	if PlanExists(workDir) {
		t.Fatal("PlanExists should be false before a plan path is created")
	}
	if plan, err := LoadPlan(workDir); err != nil || plan != "" {
		t.Fatalf("LoadPlan before creation = %q, %v; want empty", plan, err)
	}

	path := GetOrCreatePlanPath(workDir)
	if got := GetPlanFilePath(workDir); got != path {
		t.Fatalf("GetPlanFilePath = %q, want %q", got, path)
	}
	wantDir := filepath.Join(workDir, PlansDir)
	if filepath.Dir(path) != wantDir {
		t.Fatalf("plan directory = %q, want %q", filepath.Dir(path), wantDir)
	}
	if !regexp.MustCompile(`^[a-z]+-[a-z]+-\d{4}-\d{4}\.md$`).MatchString(filepath.Base(path)) {
		t.Fatalf("plan file name = %q", filepath.Base(path))
	}
	if PlanExists(workDir) {
		t.Fatal("PlanExists should be false before SavePlan")
	}
	if plan, err := LoadPlan(workDir); err != nil || plan != "" {
		t.Fatalf("LoadPlan before save = %q, %v; want empty", plan, err)
	}

	if err := SavePlan(workDir, "# Plan\nstep 1"); err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	if !PlanExists(workDir) {
		t.Fatal("PlanExists should be true after SavePlan")
	}
	if plan, err := LoadPlan(workDir); err != nil || plan != "# Plan\nstep 1" {
		t.Fatalf("LoadPlan = %q, %v; want saved content", plan, err)
	}

	if err := SavePlan(workDir, "updated"); err != nil {
		t.Fatalf("SavePlan overwrite: %v", err)
	}
	if plan, err := LoadPlan(workDir); err != nil || plan != "updated" {
		t.Fatalf("LoadPlan after overwrite = %q, %v", plan, err)
	}

	ResetPlanPath()
	if PlanExists(workDir) {
		t.Fatal("PlanExists should be false after ResetPlanPath")
	}
	if plan, err := LoadPlan(workDir); err != nil || plan != "" {
		t.Fatalf("LoadPlan after reset = %q, %v; want empty", plan, err)
	}
	newPath := GetPlanFilePath(workDir)
	if filepath.Dir(newPath) != wantDir {
		t.Fatalf("new plan directory = %q, want %q", filepath.Dir(newPath), wantDir)
	}
}
