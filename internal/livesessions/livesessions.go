package livesessions

import (
	"errors"
	"io/fs"
	"slices"
	"time"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/runs"
	"github.com/rztaylor/flashheart/internal/store"
)

// Projects lists the live projects of the root (store.Store).
type Projects interface {
	Projects() ([]string, error)
}

// EventReader reads a project's event log from a time on (events.Log).
type EventReader interface {
	Read(project string, since time.Time, fn func(events.Event)) error
}

// For returns the live sessions a project merge asks about
// (store.LiveSessions). Each call reads the run window (runs.Lookback) of
// every live project's log, folds it in time order as the board does (a
// run's claim on another project's ticket sits in that project's log),
// and lists every run not Ended: its home project and the ticket its
// claim holds within the lease, if any. A root or log that cannot be read
// is an error, so nothing is merged without knowing who is working.
func For(projects Projects, log EventReader, settings runs.Settings, now func() time.Time) store.LiveSessions {
	return func() ([]store.LiveSession, error) {
		at := now().UTC()
		names, err := projects.Projects()
		if err != nil {
			return nil, err
		}
		var all []events.Event
		for _, name := range names {
			err := log.Read(name, at.Add(-runs.Lookback), func(e events.Event) { all = append(all, e) })
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}
		slices.SortStableFunc(all, func(a, b events.Event) int { return a.Time.Compare(b.Time) })
		set := runs.NewSet()
		for _, e := range all {
			set.Apply(e)
		}
		var live []store.LiveSession
		for _, view := range set.Views(at, settings, nil) {
			if view.State == runs.Ended {
				continue
			}
			session := store.LiveSession{Run: view.ID, Project: view.Project}
			if view.Link.By == runs.LinkClaim && at.Sub(view.LastActivity) < settings.Lease {
				session.Claim = view.Link.Ticket
			}
			live = append(live, session)
		}
		return live, nil
	}
}
