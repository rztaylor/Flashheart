package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/store"
)

// Info is the GET /api/info response.
type Info struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	Commit          string `json:"commit"`
	BuildDate       string `json:"buildDate"`
	ProtocolVersion int    `json:"protocolVersion"`
	Root            string `json:"root"`
	Theme           string `json:"theme"`
	// Answers reports whether this server records answers to agents'
	// questions; without it the board shows questions read-only (RUN-8).
	Answers bool `json:"answers"`
}

// Options configures the API handler. Board endpoints are served when Board
// is set.
type Options struct {
	Info  Info
	Board BoardSource
	Files FileSource
	// Writer enables the write endpoints; without it the API is read-only.
	Writer Writer
	// Events records answers to agents' questions (RUN-8), which need it
	// and Writer, and the human's ticket writes (agent-protocol §3).
	Events *events.Log
	// Now is the clock answers and the human's ticket writes are stamped
	// with; nil means time.Now.
	Now func() time.Time
	// DoneLimit is how many done tickets a board shows by default (VIEW-1);
	// zero shows all.
	DoneLimit int
	// Stopping is closed when the server starts shutting down; it releases
	// long-polls so they never hold up the drain.
	Stopping <-chan struct{}
	// LongPoll bounds how long GET /api/changes waits (default 20s).
	LongPoll time.Duration
	// AnsweredBy names who answers agents' questions from the board
	// (config.Answerer); empty means "the user".
	AnsweredBy string
	// LiveSessions tells a project merge which agent sessions are live
	// (livesessions.For); MergeHistory carries the source's event log,
	// activity state and inboxes (events.History). Without MergeHistory
	// the merge endpoints answer read_only (FH-207).
	LiveSessions store.LiveSessions
	MergeHistory store.MergeHistory
}

// New returns the handler for every /api/ route.
func New(options Options) http.Handler {
	info := options.Info
	info.Name = "Flashheart"
	info.Answers = options.Writer != nil && options.Events != nil
	mux := http.NewServeMux()
	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET for /api/info")
			return
		}
		writeJSON(w, http.StatusOK, info)
	})
	if options.Board != nil {
		if options.Now == nil {
			options.Now = time.Now
		}
		if options.LongPoll <= 0 {
			options.LongPoll = 20 * time.Second
		}
		boardAPI{
			board: options.Board, files: options.Files, root: info.Root, doneLimit: options.DoneLimit,
			stopping: options.Stopping, longPoll: options.LongPoll, write: options.Writer, events: options.Events,
			now: options.Now, answering: &sync.Mutex{}, preferring: &sync.RWMutex{}, answeredBy: answerer(options.AnsweredBy),
			liveSessions: options.LiveSessions, mergeHistory: options.MergeHistory,
		}.register(mux)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "No such API endpoint")
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// ErrorCodes are every code an error response carries (error.code): the
// part of an error the browser may branch on, the message being for
// people. A handler uses one of these, as a literal (TestErrorCodes
// holds the handlers to the list); testdata/vocabulary.json carries it to
// the frontend's tests (FH-97).
var ErrorCodes = []string{
	"already_answered", "answered_in_session", "board_unavailable", "board_unreadable", "busy",
	"config_unreadable", "confirm_blocked", "conflict", "delivered", "exists", "invalid_input",
	"key_fixed", "key_taken", "merge_refused", "method_not_allowed", "needs_repair", "not_found", "not_in_review",
	"not_live", "open_request", "read_only", "title_taken", "too_large", "type_not_allowed", "unreadable", "write_failed",
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	type body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	writeJSON(w, status, map[string]body{"error": {Code: code, Message: message}})
}

func answerer(name string) string {
	if name == "" {
		return "the user"
	}
	return name
}
