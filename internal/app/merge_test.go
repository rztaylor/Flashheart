package app

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/config"
	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/store"
)

// Merging a project from the board (FH-207) needs Singleserve's
// authentication for the preview and the merge, asks the event logs who is
// working, and records the merge in the target's log by the person.
func TestMergingAProjectNeedsTheBoardsAuthentication(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "board")
	if err := os.CopyFS(root, os.DirFS(sampleRoot(t))); err != nil {
		t.Fatal(err)
	}
	_, launch := startRuntimeWith(t, Options{Root: root}, config.Defaults(), nil)
	unauthenticated := &http.Client{Transport: &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, launch.Address())
		},
	}}
	preview := launch.BaseURL() + "api/projects/beta/merge?target=alpha"
	merge := launch.BaseURL() + "api/projects/beta/merge"

	response, err := unauthenticated.Get(preview)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated preview status = %d, want 401", response.StatusCode)
	}

	response, err = launch.Client().Get(preview)
	if err != nil {
		t.Fatal(err)
	}
	var plan struct {
		Token    string            `json:"token"`
		Refusals []json.RawMessage `json:"refusals"`
	}
	_ = json.NewDecoder(response.Body).Decode(&plan)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || plan.Token == "" || len(plan.Refusals) != 0 {
		t.Fatalf("preview status = %d, %+v", response.StatusCode, plan)
	}

	body := `{"target":"alpha","token":"` + plan.Token + `"}`
	response, err = unauthenticated.Post(merge, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated merge status = %d, want 401", response.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(root, "beta", "project.yaml")); err != nil {
		t.Fatalf("an unauthenticated merge moved beta: %v", err)
	}

	response, err = launch.Client().Post(merge, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("merge status = %d", response.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(root, "alpha", "tickets", "BE-1-hello", "BE-1-hello.md")); err != nil {
		t.Errorf("BE-1 did not move into alpha: %v", err)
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
}

// A live session working in the project is found in its log and refuses
// the merge.
func TestMergeIsRefusedWhileASessionWorksInTheProject(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "board")
	if err := os.CopyFS(root, os.DirFS(sampleRoot(t))); err != nil {
		t.Fatal(err)
	}
	files := store.New(root)
	t.Cleanup(func() { files.Close() })
	start := events.Event{Time: time.Now().UTC().Add(-time.Minute), Run: "claude:live", Agent: "claude", Project: "beta",
		Kind: events.RunStart, Data: events.RunStartData{Kind: events.KindSession}}
	if err := events.New(files).Append(start); err != nil {
		t.Fatal(err)
	}
	_, launch := startRuntimeWith(t, Options{Root: root}, config.Defaults(), nil)
	response, err := launch.Client().Get(launch.BaseURL() + "api/projects/beta/merge?target=alpha")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct {
		Refusals []struct{ Reason string } `json:"refusals"`
	}
	_ = json.NewDecoder(response.Body).Decode(&plan)
	response.Body.Close()
	if len(plan.Refusals) != 1 || plan.Refusals[0].Reason != "live-session" {
		t.Errorf("refusals = %+v", plan.Refusals)
	}
}
