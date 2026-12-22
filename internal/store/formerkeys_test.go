package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// former_keys lists keys a project used to have (FH-203): an entry that is
// not a key, repeats, or is the project's own key warns and is left out.
func TestParseProjectFileReadsFormerKeys(t *testing.T) {
	t.Parallel()

	f := parseProjectFile("com", []byte("key: COM\nformer_keys: [CCP, bad, CCP, COM, OLD]\n"))
	if !slices.Equal(f.FormerKeys, []string{"CCP", "OLD"}) {
		t.Errorf("former keys = %q", f.FormerKeys)
	}
	if len(f.Warnings) != 3 || !strings.Contains(f.Warnings[0], `former key "bad"`) ||
		!strings.Contains(f.Warnings[1], "former key CCP is listed twice") || !strings.Contains(f.Warnings[2], "former key COM is the project's key") {
		t.Errorf("warnings = %q", f.Warnings)
	}
	if one := parseProjectFile("com", []byte("key: COM\nformer_keys: CCP\n")); !slices.Equal(one.FormerKeys, []string{"CCP"}) || len(one.Warnings) != 0 {
		t.Errorf("single value = %+v", one)
	}
	if wrong := parseProjectFile("com", []byte("key: COM\nformer_keys:\n  a: CCP\n")); wrong.FormerKeys != nil || len(wrong.Warnings) != 1 || wrong.readable("former_keys") {
		t.Errorf("wrong type = %+v", wrong)
	}
}

func TestFormerKeyTicketsBelongToTheProject(t *testing.T) {
	t.Parallel()

	s, root := writable(t)
	write(t, filepath.Join(root, "alpha", "project.yaml"), "key: AL\nnext_id: 9\nformer_keys: [OLD]\n")
	write(t, filepath.Join(root, "alpha", "tickets", "OLD-50-legacy", "OLD-50-legacy.md"), "---\nid: OLD-50\nstatus: backlog\ntype: feature\npriority: low\ncreated: 2026-10-01\n---\n\n# Legacy\n")
	project, err := s.ReadProject("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(project.FormerKeys, []string{"OLD"}) || project.NextID != 9 {
		t.Errorf("former keys %q, next id %d", project.FormerKeys, project.NextID)
	}
	for _, ticket := range project.Tickets {
		if ticket.ID == "OLD-50" && len(ticket.Warnings) != 0 {
			t.Errorf("OLD-50 warnings = %q", ticket.Warnings)
		}
	}
	b, _, err := s.ReadBoard()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range b.Projects {
		if len(p.Warnings) != 0 {
			t.Errorf("project %s warnings = %q", p.Name, p.Warnings)
		}
	}
	// New tickets are numbered under the current key; former-key numbers
	// do not move next_id.
	created, err := s.CreateTicket("alpha", NewTicket{Title: "New"})
	if err != nil || created.ID != "AL-9" {
		t.Errorf("created = %+v, %v", created, err)
	}
}

// A former key is taken like a current one, while the project is live,
// archived, and once it is deleted (KEY-5).
func TestFormerKeysStayTaken(t *testing.T) {
	t.Parallel()

	s, root := writable(t)
	write(t, filepath.Join(root, "alpha", "project.yaml"), "key: AL\nnext_id: 9\nformer_keys: [OLD]\n")
	write(t, filepath.Join(root, "gamma", "project.yaml"), "name: Gamma\n")
	var taken *KeyTakenError
	if err := s.SetProjectKey("gamma", "OLD"); !errors.As(err, &taken) || !slices.Contains(taken.InUse, "OLD") {
		t.Errorf("former key of a live project: %v", err)
	}
	if err := s.ArchiveProject("alpha"); err != nil {
		t.Fatal(err)
	}
	archived, err := s.ArchivedProjects()
	if err != nil || len(archived) != 1 || !slices.Equal(archived[0].FormerKeys, []string{"OLD"}) {
		t.Fatalf("archived = %+v, %v", archived, err)
	}
	if err := s.SetProjectKey("gamma", "OLD"); !errors.As(err, &taken) {
		t.Errorf("former key of an archived project: %v", err)
	}
	plan, err := s.PlanProjectDelete("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteArchivedProject("alpha", plan.Token); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProjectKey("gamma", "OLD"); !errors.As(err, &taken) {
		t.Errorf("former key of a deleted project: %v", err)
	}
	retired, _ := os.ReadFile(filepath.Join(root, ".flashheart", "retired.yaml"))
	if !strings.Contains(string(retired), "OLD") || !strings.Contains(string(retired), "AL") {
		t.Errorf("retired.yaml =\n%s", retired)
	}
}
