package hooks

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/store"
)

// After its project is merged, a repository's hooks record in the project
// it joined, though the cwd cache resolved it before the merge (FH-210).
func TestAMergedProjectsRepositoryRecordsInTheProjectItJoined(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	cwd := repo(t)
	run(t, root, "UserPromptSubmit", "s1 "+cwd, fake{})
	if _, err := os.Stat(filepath.Join(root, ".flashheart", "cache", "cwd.json")); err != nil {
		t.Fatalf("cwd cache not primed: %v", err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "com", "project.yaml"), "key: COM\nname: com\n")
	s, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetProjectKey("demo", "DEM"); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanProjectMerge("demo", "com", nil)
	if err != nil || plan.Refused() {
		t.Fatalf("plan = %+v, %v", plan.Refusals, err)
	}
	if _, err := s.MergeProject("demo", "com", plan.Token, nil, events.History{Activity: CombineActivity}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	run(t, root, "UserPromptSubmit", "s2 "+cwd, fake{})
	if _, err := os.Stat(filepath.Join(root, "demo")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the merged project was recreated: %v", err)
	}
	found := false
	for _, event := range readEvents(t, root, "com") {
		found = found || event.Run == "fake:s2" && event.Project == "com"
	}
	if !found {
		t.Error("the turn after the merge was not recorded in com")
	}
	if log := errorLog(t, root); log != "" {
		t.Errorf("hook-errors.log = %q", log)
	}
}
