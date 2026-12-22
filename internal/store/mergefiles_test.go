package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const badge = "\x89PNG\r\n\x1a\nbadge"

// keptFiles are the source files no other step carries, at every level.
var keptFiles = []string{
	"notes.md", "designs/a/logo.svg", "tickets/ideas.txt", ".archive/old.txt",
	".archive/tickets/loose.txt", "workstreams/plan.txt",
}

// putKept adds keptFiles, Finder files and a badge image to ccp.
func putKept(t *testing.T, root string) {
	t.Helper()
	for _, name := range keptFiles {
		write(t, filepath.Join(root, "ccp", filepath.FromSlash(name)), "mine: "+name)
	}
	for _, dir := range []string{"", "tickets", "workstreams", ".archive"} {
		write(t, filepath.Join(root, "ccp", dir, ".DS_Store"), "finder")
	}
	project := filepath.Join(root, "ccp", "project.yaml")
	write(t, project, readText(t, project)+"image: logo.png\n")
	write(t, filepath.Join(root, "ccp", "logo.png"), badge)
}

func dropTargetImage(t *testing.T, root string) {
	t.Helper()
	project := filepath.Join(root, "com", "project.yaml")
	write(t, project, strings.Replace(readText(t, project), "image: image.png\n", "", 1))
	if err := os.Remove(filepath.Join(root, "com", "image.png")); err != nil {
		t.Fatal(err)
	}
}

func checkKept(t *testing.T, files map[string]string, folder string) {
	t.Helper()
	for _, name := range keptFiles {
		if got := files[folder+"/"+name]; got != "mine: "+name {
			t.Errorf("%s/%s = %q", folder, name, got)
		}
	}
	for name := range files {
		if strings.HasSuffix(name, ".DS_Store") || strings.HasPrefix(name, "ccp/") {
			t.Errorf("%s is left", name)
		}
	}
}

func TestMergeKeepsTheSourcesOtherFiles(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	putKept(t, root)
	plan := merge(t, s)
	// com has a badge of its own, so ccp's is kept with the other files.
	want := []string{"designs", "logo.png", "notes.md", "tickets/ideas.txt", ".archive/old.txt", ".archive/tickets/loose.txt", "workstreams/plan.txt"}
	if plan.Image != "" || plan.KeptIn != ".flashheart/merged/ccp" || !slices.Equal(plan.Kept, want) {
		t.Errorf("image %q, kept %q in %q", plan.Image, plan.Kept, plan.KeptIn)
	}
	files := rootFiles(t, root)
	checkKept(t, files, ".flashheart/merged/ccp")
	if files[".flashheart/merged/ccp/logo.png"] != badge {
		t.Error("the source's badge was not kept")
	}
	if project := parseProjectFile("com", []byte(files["com/project.yaml"])); project.Image != "image.png" {
		t.Errorf("com's image = %q", project.Image)
	}
}

func TestMergeGivesTheBadgeToATargetWithNone(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	putKept(t, root)
	dropTargetImage(t, root)
	plan := merge(t, s)
	if plan.Image != "logo.png" || slices.Contains(plan.Kept, "logo.png") {
		t.Errorf("image %q, kept %q", plan.Image, plan.Kept)
	}
	if got := readText(t, filepath.Join(root, "com", "logo.png")); got != badge {
		t.Errorf("com/logo.png = %q", got)
	}
	project, err := s.ReadProject("com")
	if err != nil || project.Image != "logo.png" || len(project.Warnings) != 0 {
		t.Errorf("com image = %q, warnings %q, %v", project.Image, project.Warnings, err)
	}
}

// A project of the same name merged before keeps its files apart.
func TestMergeKeepsFilesApartFromAnEarlierMerges(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	putKept(t, root)
	write(t, filepath.Join(root, ".flashheart", "merged", "ccp", "notes.md"), "earlier")
	if plan := merge(t, s); plan.KeptIn != ".flashheart/merged/ccp-2" {
		t.Errorf("kept in %q", plan.KeptIn)
	}
	files := rootFiles(t, root)
	checkKept(t, files, ".flashheart/merged/ccp-2")
	if files[".flashheart/merged/ccp/notes.md"] != "earlier" {
		t.Error("the earlier merge's file changed")
	}
}

func TestMergeWithNothingToKeepMakesNoFolder(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	write(t, filepath.Join(root, "ccp", ".DS_Store"), "finder")
	if plan := merge(t, s); len(plan.Kept) != 0 || plan.KeptIn != "" {
		t.Errorf("kept %q in %q", plan.Kept, plan.KeptIn)
	}
	if s.Exists(mergedDir) {
		t.Error("an empty merged folder was made")
	}
}

// Cut short at any point of the files step, or of removing the folder, the
// merge finishes with every file kept and the badge set.
func TestAnInterruptedMergeKeepsEveryFile(t *testing.T) {
	t.Parallel()

	points := []string{"image", "step files", "step source", "kept designs", "kept notes.md", "kept tickets/ideas.txt", "kept workstreams/plan.txt"}
	for _, point := range points {
		t.Run(point, func(t *testing.T) {
			t.Parallel()
			s, root := mergeStore(t)
			putKept(t, root)
			dropTargetImage(t, root)
			plan, err := s.PlanProjectMerge("ccp", "com", nil)
			if err != nil {
				t.Fatal(err)
			}
			crash := errors.New("crash")
			s.mergeFault = func(at string) error {
				if at == point {
					return crash
				}
				return nil
			}
			if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); !errors.Is(err, crash) {
				t.Fatalf("err = %v", err)
			}
			s.mergeFault = nil
			if _, err := s.ResumeMerge(testHistory{}); err != nil {
				t.Fatal(err)
			}
			checkKept(t, rootFiles(t, root), ".flashheart/merged/ccp")
			if project, err := s.ReadProject("com"); err != nil || project.Image != "logo.png" {
				t.Errorf("com image = %q, %v", project.Image, err)
			}
		})
	}
}
