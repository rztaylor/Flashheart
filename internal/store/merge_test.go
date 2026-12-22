package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/board"
	"github.com/rztaylor/flashheart/internal/mdfile"
)

const mergeConfig = "version: 2\nui:\n  theme: dark\n  scopes:\n    ccp: {view: table, workstream: {include: [ui]}}\n  expanded_workstreams:\n    ccp: [ui, api]\n    com: [billing]\n"

// mergeStore is mergeRoot with UI preferences and history in both
// projects (putHistory), opened at a fixed clock.
func mergeStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := mergeRoot(t)
	write(t, filepath.Join(root, ".flashheart", "config.yaml"), mergeConfig)
	putHistory(t, root)
	s := open(t, root)
	s.SetClock(func() time.Time { return fixedNow })
	return s, root
}

func merge(t *testing.T, s *Store) MergePlan {
	t.Helper()
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil || plan.Refused() {
		t.Fatalf("plan = %+v, %v", plan.Refusals, err)
	}
	merged, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	return merged
}

func readText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMergeProjectMovesEverythingKeepingIDs(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	before := rootFiles(t, root)
	plan := merge(t, s)
	after := rootFiles(t, root)
	if plan.Renames()["ui"] != "ccp-ui" {
		t.Errorf("renames = %v", plan.Renames())
	}

	// Every source file is in the target at the same place in its
	// ticket folder, unchanged but for the renamed workstream.
	for name, content := range before {
		rest, ok := strings.CutPrefix(name, "ccp/")
		if !ok || strings.HasPrefix(rest, ".flashheart/") || rest == "project.yaml" || strings.HasPrefix(rest, "workstreams/") {
			continue
		}
		moved, ok := after["com/"+rest]
		if !ok {
			t.Errorf("%s did not move", name)
			continue
		}
		if !strings.Contains(content, "workstream: ui\n") {
			if moved != content {
				t.Errorf("com/%s =\n%s\nwant\n%s", rest, moved, content)
			}
			continue
		}
		// A ticket of the renamed workstream names it by its new slug.
		doc := mdfile.Parse([]byte(moved))
		if field, _ := doc.String("workstream"); field != "ccp-ui" || doc.Body != mdfile.Parse([]byte(content)).Body {
			t.Errorf("com/%s =\n%s", rest, moved)
		}
	}
	for name := range after {
		if strings.HasPrefix(name, "ccp/") {
			t.Errorf("%s is left in the source", name)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "ccp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("source folder: %v", err)
	}

	// Workstreams: the clashing one renamed, references rewritten; the
	// target's own untouched.
	renamed := mdfile.Parse([]byte(after["com/workstreams/ccp-ui.md"]))
	if slug, _ := renamed.String("slug"); slug != "ccp-ui" || !slices.Equal(renamed.List("tickets"), []string{"CCP-1", "CCP-2"}) || !slices.Equal(renamed.List("depends-on-workstreams"), []string{"api"}) {
		t.Errorf("ccp-ui.md =\n%s", after["com/workstreams/ccp-ui.md"])
	}
	if after["com/workstreams/api.md"] != before["ccp/workstreams/api.md"] {
		t.Errorf("api.md changed")
	}
	for _, name := range []string{"com/workstreams/ui.md", "com/workstreams/billing.md", "com/tickets/COM-1-checkout/COM-1-checkout.md", "com/image.png", "ops/tickets/OPS-1-deploy/OPS-1-deploy.md"} {
		if after[name] != before[name] {
			t.Errorf("%s changed:\n%s", name, after[name])
		}
	}

	// project.yaml: keys, repos and retired ids added; the rest kept.
	project := parseProjectFile("com", []byte(after["com/project.yaml"]))
	if project.Key != "COM" || project.Name != "Commerce" || project.NextID != 3 || project.Image != "image.png" ||
		!slices.Equal(project.FormerKeys, []string{"CCP", "OLD"}) || !slices.Equal(project.Repos, []string{"/src/com", "/src/shared", "/src/ccp"}) ||
		!slices.Equal(project.Retired, []string{"CCP-3"}) || len(project.Warnings) != 0 {
		t.Errorf("project.yaml =\n%s", after["com/project.yaml"])
	}
	if _, ok := after[".flashheart/retired.yaml"]; ok {
		t.Errorf("retired.yaml = %s", after[".flashheart/retired.yaml"])
	}
	if _, ok := after[mergeJournalFile]; ok {
		t.Error("the journal is left")
	}

	// Preferences moved, renamed.
	config := after[".flashheart/config.yaml"]
	if strings.Contains(config, "ccp:") || !strings.Contains(config, "com: [billing, ccp-ui, api]") || !strings.Contains(config, "include: [ccp-ui]") || !strings.Contains(config, "theme: dark") {
		t.Errorf("config.yaml =\n%s", config)
	}

	// The board reads it: every ticket in com, no warnings, and OPS-1's
	// dependency still resolves.
	b, _, err := s.ReadBoard()
	if err != nil {
		t.Fatal(err)
	}
	var com *board.Project
	for index := range b.Projects {
		if b.Projects[index].Name == "com" {
			com = &b.Projects[index]
		}
		if b.Projects[index].Name == "ccp" {
			t.Error("ccp is still a project")
		}
	}
	if com == nil || !slices.Equal(sorted(ticketIDs(com.Tickets)), []string{"CCP-1", "COM-1", "OLD-9"}) {
		t.Fatalf("com = %+v", com)
	}
	if len(com.Warnings) != 0 {
		t.Errorf("com warnings = %q", com.Warnings)
	}
	for _, ticket := range com.Tickets {
		if len(ticket.Warnings) != 0 {
			t.Errorf("%s warnings = %q", ticket.ID, ticket.Warnings)
		}
	}
	if !slices.Contains(com.Archived, "CCP-2") {
		t.Errorf("archived = %q", com.Archived)
	}
	// OPS-1 waits on CCP-1, found in com.
	reasons := board.Analyze(b).Blocked[board.Ref{Project: "ops", ID: "OPS-1"}]
	if len(reasons) != 1 || reasons[0].Ticket != (board.Ref{Project: "com", ID: "CCP-1"}) || reasons[0].Missing {
		t.Errorf("OPS-1 blocked by %+v", reasons)
	}
	// The source's key is taken by com now.
	if err := s.SetProjectKey("ops", "CCP"); err == nil {
		t.Error("another project took the merged key")
	}
}

func sorted(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}

func TestMergeProjectRefusesAStaleToken(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "ccp", "tickets", "CCP-1-panel", "CCP-1-panel.md"), mergeTicket("CCP-1", "Panel v2", ""))
	before := rootFiles(t, root)
	var conflict *ConflictError
	if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); !errors.As(err, &conflict) || !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	if got := rootFiles(t, root); len(got) != len(before) {
		t.Errorf("a stale merge wrote files")
	}
}

func TestMergeProjectRefusesWhatThePreviewRefuses(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil {
		t.Fatal(err)
	}
	before := rootFiles(t, root)
	live := func() ([]LiveSession, error) { return []LiveSession{{Run: "claude:x", Project: "ccp"}}, nil }
	var refused *MergeRefusedError
	if _, err := s.MergeProject("ccp", "com", plan.Token, live, testHistory{}); !errors.As(err, &refused) || refused.Refusals[0].Reason != RefuseLiveSession || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v", err)
	}
	if got := rootFiles(t, root); len(got) != len(before) {
		t.Errorf("a refused merge wrote files")
	}
}

func TestMergeProjectRefusesSymbolicLinks(t *testing.T) {
	t.Parallel()

	for name, link := range map[string]func(t *testing.T, root string){
		"source folder": func(t *testing.T, root string) {
			if err := os.Rename(filepath.Join(root, "ccp"), filepath.Join(root, "_ccp")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("_ccp", filepath.Join(root, "ccp")); err != nil {
				t.Fatal(err)
			}
		},
		"source ticket folder": func(t *testing.T, root string) {
			write(t, filepath.Join(root, "_elsewhere", "CCP-7-x", "CCP-7-x.md"), mergeTicket("CCP-7", "X", ""))
			if err := os.Symlink(filepath.Join(root, "_elsewhere", "CCP-7-x"), filepath.Join(root, "ccp", "tickets", "CCP-7-x")); err != nil {
				t.Fatal(err)
			}
		},
		"target tickets": func(t *testing.T, root string) {
			if err := os.Rename(filepath.Join(root, "com", "tickets"), filepath.Join(root, "_tickets")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "_tickets"), filepath.Join(root, "com", "tickets")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, root := mergeStore(t)
			link(t, root)
			before := rootFiles(t, root)
			plan, err := s.PlanProjectMerge("ccp", "com", nil)
			if err == nil && !plan.Refused() {
				_, err = s.MergeProject("ccp", "com", plan.Token, nil, testHistory{})
			}
			if err == nil && !plan.Refused() {
				t.Fatal("a merge through a link went ahead")
			}
			if got := rootFiles(t, root); len(got) != len(before) {
				t.Errorf("a refused merge wrote files")
			}
			if _, err := os.Stat(filepath.Join(root, mergeJournalFile)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("journal: %v", err)
			}
		})
	}
}

// mergePoints lists the points a merge of mergeStore reaches, in order.
func mergePoints(t *testing.T) []string {
	t.Helper()
	s, _ := mergeStore(t)
	var points []string
	s.mergeFault = func(point string) error {
		points = append(points, point)
		return nil
	}
	merge(t, s)
	return points
}

// A merge cut short at any point leaves its journal; finishing it, by
// ResumeMerge or the next merge, gives the same board as a merge that was
// never interrupted.
func TestAnInterruptedMergeConverges(t *testing.T) {
	t.Parallel()

	s, clean := mergeStore(t)
	merge(t, s)
	want := rootFiles(t, clean)
	points := mergePoints(t)
	for _, required := range []string{"journal", "step renames", "step project", "ticket tickets/CCP-1-panel", "ticket .archive/tickets/CCP-2-gone", "step tickets", "workstream api.md", "step workstreams", "step preferences",
		"event 2026-10-04.jsonl", "event 2026-10-05.jsonl", "step events", "activity claude--s1.json", "activity claude--s2.json", "step activity",
		"inbox claude--s1.jsonl", "inbox claude--s2.jsonl", "step inboxes", "step record", "step source"} {
		if !slices.Contains(points, required) {
			t.Fatalf("points = %q, missing %q", points, required)
		}
	}
	for index, point := range points {
		t.Run(point, func(t *testing.T) {
			t.Parallel()
			s, root := mergeStore(t)
			crash := errors.New("crash")
			s.mergeFault = func(at string) error {
				if at == point {
					return crash
				}
				return nil
			}
			plan, err := s.PlanProjectMerge("ccp", "com", nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); !errors.Is(err, crash) {
				t.Fatalf("err = %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, mergeJournalFile)); err != nil {
				t.Fatalf("journal after the crash: %v", err)
			}
			// While unfinished, a preview says so.
			if preview, err := s.PlanProjectMerge("ops", "com", nil); err != nil || !slices.Contains(refusalReasons(preview), RefuseUnfinished) {
				t.Errorf("preview while unfinished = %+v, %v", preview.Refusals, err)
			}
			s.mergeFault = nil
			if index%2 == 0 {
				journal, err := s.ResumeMerge(testHistory{})
				if err != nil || journal == nil || journal.Source != "ccp" || journal.Target != "com" {
					t.Fatalf("resume = %+v, %v", journal, err)
				}
			} else {
				// The next merge call finishes it first; this one then
				// finds nothing to merge.
				if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); err == nil {
					t.Error("merging a merged project again went ahead")
				}
			}
			got := rootFiles(t, root)
			for name, content := range want {
				if got[name] != content {
					t.Errorf("%s =\n%s\nwant\n%s", name, got[name], content)
				}
			}
			for name := range got {
				if _, ok := want[name]; !ok {
					t.Errorf("extra file %s", name)
				}
			}
		})
	}
}

// A workstream rename cut short inside its write (the new file written,
// the old one and the references not yet) is finished by the resume.
func TestAResumedMergeFinishesAHalfDoneRename(t *testing.T) {
	t.Parallel()

	s, clean := mergeStore(t)
	merge(t, s)
	want := rootFiles(t, clean)

	s, root := mergeStore(t)
	crash := errors.New("crash")
	s.mergeFault = func(at string) error {
		if at == "journal" {
			return crash
		}
		return nil
	}
	plan, _ := s.PlanProjectMerge("ccp", "com", nil)
	if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); !errors.Is(err, crash) {
		t.Fatalf("err = %v", err)
	}
	old := readText(t, filepath.Join(root, "ccp", "workstreams", "ui.md"))
	write(t, filepath.Join(root, "ccp", "workstreams", "ccp-ui.md"), strings.Replace(old, "slug: ui", "slug: ccp-ui", 1))
	s.mergeFault = nil
	if _, err := s.ResumeMerge(testHistory{}); err != nil {
		t.Fatal(err)
	}
	got := rootFiles(t, root)
	for name, content := range want {
		if got[name] != content {
			t.Errorf("%s =\n%s\nwant\n%s", name, got[name], content)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d files, want %d", len(got), len(want))
	}
}

func TestResumeMergeWithoutAJournalDoesNothing(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	before := rootFiles(t, root)
	if journal, err := s.ResumeMerge(testHistory{}); journal != nil || err != nil {
		t.Errorf("resume = %+v, %v", journal, err)
	}
	if got := rootFiles(t, root); len(got) != len(before) {
		t.Error("resume wrote files")
	}
}

// A journal that cannot be read stops merges instead of guessing.
func TestABrokenJournalStopsMerges(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	write(t, filepath.Join(root, mergeJournalFile), "{not json")
	if _, err := s.ResumeMerge(testHistory{}); err == nil {
		t.Error("a broken journal resumed")
	}
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil || !slices.Contains(refusalReasons(plan), RefuseUnfinished) {
		t.Errorf("plan = %+v, %v", plan.Refusals, err)
	}
}
