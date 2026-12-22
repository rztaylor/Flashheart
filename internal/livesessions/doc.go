// Package livesessions tells a project merge which agent sessions are live
// (store.LiveSessions, FH-207): serve's merge endpoints and the command
// line build it the same way, from the root, with or without the server.
//
// It owns the one rule for a live session in a merge: a run not Ended,
// from a fold of every live project's log over the run window in time
// order, with its home project and the ticket its claim holds within the
// lease. Folding and run state belong to runs, reading the log to events,
// refusing the merge to store.
package livesessions
