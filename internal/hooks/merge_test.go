package hooks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/store"
)

// What waited in a merged project's inbox for a session (an answer and a
// comment on one of its tickets) is delivered on the session's next
// prompt in the project it was merged into, the comment marked delivered
// on its ticket there (FH-206).
func TestPromptDeliversAnInboxAMergeMoved(t *testing.T) {
	t.Parallel()

	root, cwd := t.TempDir(), repo(t)
	run(t, root, "SessionStart", "s1 "+cwd, fake{})
	s, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetProjectKey("demo", "DM"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "old", "tickets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "old", "project.yaml"), []byte("key: OL\nnext_id: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateTicket("old", store.NewTicket{Title: "Colour the header"})
	if err != nil {
		t.Fatal(err)
	}
	id := "fake:s1"
	comment, _, err := s.As("Robert").AddComment("old", created.ID, store.Merge, store.NewComment{Body: "Use the blue one.", SentTo: id})
	if err != nil {
		t.Fatal(err)
	}
	log := events.New(s)
	for _, e := range []events.Entry{
		{Type: events.EntryAnswer, ID: "q-1", Run: id, Ticket: created.ID, Question: "Which schema?", Text: "v2", By: "Robert"},
		{Type: events.EntryComment, ID: comment.ID, Run: id, Ticket: created.ID, Project: "old", Text: "Use the blue one.", By: "Robert"},
	} {
		if err := log.Queue("old", e); err != nil {
			t.Fatal(err)
		}
	}

	plan, err := s.PlanProjectMerge("old", "demo", nil)
	if err != nil || plan.Refused() {
		t.Fatalf("plan = %+v, %v", plan.Refusals, err)
	}
	if _, err := s.MergeProject("old", "demo", plan.Token, nil, events.History{Activity: CombineActivity}); err != nil {
		t.Fatal(err)
	}

	out := run(t, root, "Prompt", "s1 "+cwd, fake{})
	for _, part := range []string{`"Which schema?" → "v2" (Robert)`, `- ` + created.ID + ` (Robert): "Use the blue one."`} {
		if !strings.Contains(out, part) {
			t.Errorf("prompt output missing %q:\n%s", part, out)
		}
	}
	if deliveredOn(t, root, created.ID, comment.ID).IsZero() {
		t.Error("the comment is not marked delivered on its ticket in demo")
	}
	if got := commentsDelivered(t, root); !slices.Equal(got, []string{id + " " + comment.ID + " comment"}) {
		t.Errorf("comments delivered = %v", got)
	}
	if got := delivered(t, root); !slices.Equal(got, []string{"q-1"}) {
		t.Errorf("answers delivered = %v", got)
	}
	if log := errorLog(t, root); log != "" {
		t.Error(log)
	}
}

// A comment on a merged project's ticket that waited in a third project's
// inbox, queued before the merge with the merged project's name, is
// delivered on the session's next prompt and marked delivered on the
// ticket in the project it joined, with no error (FH-211).
func TestPromptDeliversAForeignInboxCommentOnAMergedTicket(t *testing.T) {
	t.Parallel()

	root, cwd := t.TempDir(), repo(t)
	run(t, root, "SessionStart", "s1 "+cwd, fake{})
	s, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetProjectKey("demo", "DM"); err != nil {
		t.Fatal(err)
	}
	for name, yaml := range map[string]string{"old": "key: OL\nnext_id: 1\n", "com": "key: COM\nnext_id: 1\n"} {
		if err := os.MkdirAll(filepath.Join(root, name, "tickets"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "project.yaml"), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	created, err := s.CreateTicket("old", store.NewTicket{Title: "Colour the header"})
	if err != nil {
		t.Fatal(err)
	}
	id := "fake:s1"
	comment, _, err := s.As("Robert").AddComment("old", created.ID, store.Merge, store.NewComment{Body: "Use the blue one.", SentTo: id})
	if err != nil {
		t.Fatal(err)
	}
	// The session's home is demo: its inbox is there.
	if err := events.New(s).Queue("demo", events.Entry{Type: events.EntryComment, ID: comment.ID, Run: id, Ticket: created.ID, Project: "old", Text: "Use the blue one.", By: "Robert"}); err != nil {
		t.Fatal(err)
	}

	plan, err := s.PlanProjectMerge("old", "com", nil)
	if err != nil || plan.Refused() {
		t.Fatalf("plan = %+v, %v", plan.Refusals, err)
	}
	if _, err := s.MergeProject("old", "com", plan.Token, nil, events.History{Activity: CombineActivity}); err != nil {
		t.Fatal(err)
	}

	out := run(t, root, "Prompt", "s1 "+cwd, fake{})
	if part := `- ` + created.ID + ` (Robert): "Use the blue one."`; !strings.Contains(out, part) {
		t.Errorf("prompt output missing %q:\n%s", part, out)
	}
	file, err := s.TicketFile("com", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	activity, _, err := s.ReadTicketActivity("com", filepath.Base(filepath.Dir(file)))
	if err != nil {
		t.Fatal(err)
	}
	if len(activity.Comments) != 1 || activity.Comments[0].Delivered.IsZero() {
		t.Errorf("the comment is not marked delivered on its ticket in com: %+v", activity.Comments)
	}
	if got := commentsDelivered(t, root); !slices.Equal(got, []string{id + " " + comment.ID + " comment"}) {
		t.Errorf("comments delivered = %v", got)
	}
	if log := errorLog(t, root); log != "" {
		t.Error(log)
	}
}
