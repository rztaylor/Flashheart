package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/index"
	"github.com/rztaylor/flashheart/internal/store"
)

// mergeAPI is a writable API over a copy of the sample board that merges
// projects, with live as the live sessions.
func mergeAPI(t *testing.T, live store.LiveSessions) (http.Handler, string) {
	t.Helper()
	root := copyBoard(t, "sample")
	files := store.New(root)
	t.Cleanup(func() { files.Close() })
	return New(Options{
		Info:         Info{Root: root, Theme: "system"},
		Board:        index.New(files, index.Options{}),
		Files:        files,
		Writer:       files.As("Robert"),
		Events:       events.New(files),
		LiveSessions: live,
		MergeHistory: events.History{},
	}), root
}

type apiError struct {
	Error struct{ Code, Message string }
}

// The preview lists what the merge moves and its token; the merge with
// that token moves beta's tickets into alpha, keeping their ids, and
// records it in alpha's log by the person.
func TestMergeAProjectFromTheBoard(t *testing.T) {
	t.Parallel()

	handler, root := mergeAPI(t, nil)
	var plan MergePlanJSON
	getJSON(t, handler, "/api/projects/beta/merge?target=alpha", http.StatusOK, &plan)
	if plan.Source != "beta" || plan.Target != "alpha" || plan.SourceKey != "BE" || plan.TargetKey != "AL" ||
		plan.LiveTickets != 1 || len(plan.Tickets) != 1 || plan.Tickets[0].ID != "BE-1" || plan.Token == "" ||
		len(plan.Refusals) != 0 || len(plan.Keys) != 2 || plan.Keys[0] != "AL" || plan.Keys[1] != "BE" {
		t.Fatalf("plan = %+v", plan)
	}

	send(t, handler, http.MethodPost, "/api/projects/beta/merge", MergeRequest{Target: "alpha", Token: plan.Token}, http.StatusOK, nil)
	if _, err := os.Stat(filepath.Join(root, "beta")); !os.IsNotExist(err) {
		t.Errorf("beta is still there: %v", err)
	}
	if detail := ticketDetail(t, handler, "BE-1"); detail.Project != "alpha" {
		t.Errorf("BE-1 is in %q", detail.Project)
	}
	files := store.New(root)
	t.Cleanup(func() { files.Close() })
	merged := false
	if err := events.New(files).Read("alpha", time.Time{}, func(e events.Event) {
		merged = merged || (e.Kind == events.ProjectMerged && e.Run == events.Human)
	}); err != nil {
		t.Fatal(err)
	}
	if !merged {
		t.Error("alpha's log does not record the merge by the person")
	}
	// beta is gone.
	getJSON(t, handler, "/api/projects/beta/merge?target=alpha", http.StatusNotFound, nil)
}

// A token from before a change is refused with a conflict and nothing
// moves; a refused plan shows its reasons with no token, and merging it
// anyway is refused.
func TestMergeRefusesAStaleTokenAndARefusedPlan(t *testing.T) {
	t.Parallel()

	sessions := []store.LiveSession{}
	handler, root := mergeAPI(t, func() ([]store.LiveSession, error) { return sessions, nil })
	var plan MergePlanJSON
	getJSON(t, handler, "/api/projects/beta/merge?target=alpha", http.StatusOK, &plan)

	var conflict apiError
	send(t, handler, http.MethodPost, "/api/projects/beta/merge", MergeRequest{Target: "alpha", Token: "stale"}, http.StatusConflict, &conflict)
	if conflict.Error.Code != "conflict" || conflict.Error.Message == "" {
		t.Errorf("conflict = %+v", conflict)
	}
	if _, err := os.Stat(filepath.Join(root, "beta", "project.yaml")); err != nil {
		t.Fatalf("beta moved: %v", err)
	}

	sessions = []store.LiveSession{{Run: "claude:abc", Project: "beta"}}
	var refused MergePlanJSON
	getJSON(t, handler, "/api/projects/beta/merge?target=alpha", http.StatusOK, &refused)
	if len(refused.Refusals) != 1 || refused.Refusals[0].Reason != "live-session" || refused.Refusals[0].Message == "" || refused.Token != "" {
		t.Fatalf("refused plan = %+v", refused)
	}
	var refusal apiError
	send(t, handler, http.MethodPost, "/api/projects/beta/merge", MergeRequest{Target: "alpha", Token: plan.Token}, http.StatusConflict, &refusal)
	if refusal.Error.Code != "merge_refused" || refusal.Error.Message == "" {
		t.Errorf("refusal = %+v", refusal)
	}
	if _, err := os.Stat(filepath.Join(root, "beta", "project.yaml")); err != nil {
		t.Fatalf("beta moved: %v", err)
	}
}

// Requests that name no project or a bad one are refused before the store
// is asked; a project merged into itself is a refusal in the plan.
func TestMergeRequestsAreChecked(t *testing.T) {
	t.Parallel()

	handler, _ := mergeAPI(t, nil)
	getJSON(t, handler, "/api/projects/beta/merge", http.StatusBadRequest, nil)
	getJSON(t, handler, "/api/projects/beta/merge?target=..%2Falpha", http.StatusBadRequest, nil)
	getJSON(t, handler, "/api/projects/nowhere/merge?target=alpha", http.StatusNotFound, nil)
	var plan MergePlanJSON
	getJSON(t, handler, "/api/projects/beta/merge?target=beta", http.StatusOK, &plan)
	if len(plan.Refusals) != 1 || plan.Refusals[0].Reason != "same-project" {
		t.Errorf("plan = %+v", plan)
	}
	getJSON(t, handler, "/api/projects/beta/merge?target=nowhere", http.StatusOK, &plan)
	if len(plan.Refusals) == 0 || plan.Refusals[0].Reason != "missing" {
		t.Errorf("plan = %+v", plan)
	}
	send(t, handler, http.MethodPost, "/api/projects/beta/merge", MergeRequest{Target: "", Token: "x"}, http.StatusBadRequest, nil)
	send(t, handler, http.MethodPost, "/api/projects/beta/merge", "not json", http.StatusBadRequest, nil)

	// A read-only server does not merge.
	root := copyBoard(t, "sample")
	files := store.New(root)
	t.Cleanup(func() { files.Close() })
	plain := New(Options{Info: Info{Root: root}, Board: index.New(files, index.Options{})})
	getJSON(t, plain, "/api/projects/beta/merge?target=alpha", http.StatusNotImplemented, nil)
}
