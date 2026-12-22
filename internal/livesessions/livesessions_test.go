package livesessions

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/runs"
	"github.com/rztaylor/flashheart/internal/store"
)

var now = time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

func board(t *testing.T, projects ...string) (*store.Store, *events.Log) {
	t.Helper()
	root := t.TempDir()
	for _, name := range projects {
		if err := os.MkdirAll(filepath.Join(root, name, "tickets"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "project.yaml"), []byte("name: "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := store.New(root)
	t.Cleanup(func() { files.Close() })
	return files, events.New(files)
}

func at(minutesAgo int) time.Time { return now.Add(-time.Duration(minutesAgo) * time.Minute) }

func event(minutesAgo int, run, project string, kind events.Kind, data any) events.Event {
	return events.Event{Time: at(minutesAgo), Run: run, Agent: "claude", Project: project, Kind: kind, Data: data}
}

func start(minutesAgo int, run, project string) events.Event {
	return event(minutesAgo, run, project, events.RunStart, events.RunStartData{Kind: events.KindSession})
}

// The live sessions are the runs not ended, each with its home project and
// the ticket it holds a live claim on, folded across every project's log
// in time order, as the board folds them.
func TestReadsLiveSessionsFromEveryProjectsLog(t *testing.T) {
	t.Parallel()

	files, log := board(t, "alpha", "beta")
	recorded := []events.Event{
		// Works in alpha.
		start(30, "claude:home", "alpha"),
		// Works in beta and claims an alpha ticket, recorded in alpha's log.
		start(20, "claude:claimer", "beta"),
		event(10, "claude:claimer", "alpha", events.Claim, events.TicketData{Ticket: "AL-1"}),
		// Ended: not live.
		start(40, "claude:ended", "alpha"),
		event(35, "claude:ended", "alpha", events.RunEnd, events.RunEndData{}),
		// Live (not stale), but silent past the lease: its claim lapsed.
		start(200, "claude:lapsed", "beta"),
		event(199, "claude:lapsed", "alpha", events.Claim, events.TicketData{Ticket: "AL-2"}),
		// The person's board writes are no run.
		events.ByHuman(at(5), "alpha", events.TicketMoved, events.TicketData{Ticket: "AL-3"}),
	}
	if err := log.Append(recorded...); err != nil {
		t.Fatal(err)
	}
	live := For(files, log, runs.DefaultSettings(), func() time.Time { return now })
	got, err := live()
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got, func(a, b store.LiveSession) int {
		switch {
		case a.Run < b.Run:
			return -1
		case a.Run > b.Run:
			return 1
		}
		return 0
	})
	want := []store.LiveSession{
		{Run: "claude:claimer", Project: "beta", Claim: "AL-1"},
		{Run: "claude:home", Project: "alpha"},
		{Run: "claude:lapsed", Project: "beta"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("live sessions = %+v, want %+v", got, want)
	}
}

// Sessions older than the run window are not read; a board without logs
// has no live sessions.
func TestNoLiveSessionsWithoutRecentEvents(t *testing.T) {
	t.Parallel()

	files, log := board(t, "alpha")
	old := start(int(runs.Lookback/time.Minute)+24*60, "claude:old", "alpha")
	if err := log.Append(old); err != nil {
		t.Fatal(err)
	}
	got, err := For(files, log, runs.DefaultSettings(), func() time.Time { return now })()
	if err != nil || len(got) != 0 {
		t.Errorf("live sessions = %+v, %v; want none", got, err)
	}
}

type failingProjects struct{}

func (failingProjects) Projects() ([]string, error) { return nil, errors.New("root unreadable") }

// A root that cannot be listed is an error, so a merge is not made
// without knowing who is working.
func TestAnUnreadableRootIsAnError(t *testing.T) {
	t.Parallel()

	_, log := board(t)
	if _, err := For(failingProjects{}, log, runs.DefaultSettings(), time.Now)(); err == nil {
		t.Error("no error")
	}
}
