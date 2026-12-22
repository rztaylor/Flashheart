// Package app composes Flashheart's HTTP surface with its Singleserve browser
// lifetime for one serve process.
//
// It owns router assembly (wiring store, events, index and api, the api
// writing as the person at the board: store.As with config's answerer; a
// project merge given livesessions and events.History, FH-207), security
// headers, finishing a project merge cut short (store.ResumeMerge, FH-205),
// the shutdown guard (no quit while a write is in flight, LIFE-2),
// expiring old files at startup and daily (event files and session inboxes
// after event_retention_days, STO-5; hook activity state after stale_hours,
// FH-82) and then moving inboxes left in the old answers/ location into
// inbox/ (D54), starting the watcher, the reference copier (references)
// and the question recorder (questionhistory, FH-190), browser opening
// with a manual-URL report, and graceful drain. It prints --debug lifecycle
// summaries and diagnostics such as a failed expiry (serve.log in the
// background); CLI parsing and
// launch presentation belong to cli, detaching to background, endpoints to
// api, static assets to webui and settings to config (read through
// store.ReadConfig).
package app
