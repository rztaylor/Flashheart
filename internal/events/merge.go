package events

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rztaylor/flashheart/internal/store"
)

// ProjectMergedData is project.merged's data: the project merged in and
// the key its tickets keep (PRJ-7, FH-206).
type ProjectMergedData struct {
	Source string `json:"source"`
	Key    string `json:"key,omitempty"`
}

// History carries a merged project's event log and session inboxes into
// the target (store.MergeHistory, FH-206): the formats are this
// package's. Activity combines one session's hook activity state in
// both projects, whose format is hooks' (hooks.CombineActivity); without
// it the target's state is kept.
type History struct {
	Activity func(target, source []byte) ([]byte, error)
}

var _ store.MergeHistory = History{}

// MergeEvents merges a day's events: the target's and the source's not
// already among them, each file's own order kept and the two interleaved
// by time, the source's recorded in project to (a claim's home too). An
// unreadable line keeps its place after the line before it. A source
// line the target holds is not added again, as many times as it holds
// it, so merging the result with the same source changes nothing.
func (History) MergeEvents(target, source []byte, from, to string) ([]byte, error) {
	kept, added := carry(target, source, func(line []byte) []byte { return renameEvent(line, from, to) })
	ours, theirs := timed(kept), timed(added)
	out := make([]byte, 0, len(target)+len(source))
	for len(ours) > 0 || len(theirs) > 0 {
		if len(ours) == 0 || len(theirs) > 0 && theirs[0].at.Before(ours[0].at) {
			out, theirs = appendLine(out, theirs[0].line), theirs[1:]
			continue
		}
		out, ours = appendLine(out, ours[0].line), ours[1:]
	}
	return out, nil
}

// MergeInbox appends the source's inbox entries the target's lacks, a
// comment or change request on a ticket of project from naming project
// to, so its delivery marks the comment where the ticket is now.
func (History) MergeInbox(target, source []byte, from, to string) ([]byte, error) {
	kept, added := carry(target, source, func(line []byte) []byte { return renameEntry(line, from, to) })
	var out []byte
	for _, line := range append(kept, added...) {
		out = appendLine(out, line)
	}
	return out, nil
}

// CombineActivity combines a session's activity state with Activity, or
// keeps the target's.
func (h History) CombineActivity(target, source []byte) ([]byte, error) {
	if h.Activity == nil {
		return target, nil
	}
	return h.Activity(target, source)
}

// MergedEvent is project.merged in the target's log, by the human, at
// the time the merge started, so the same journal gives the same line.
func (History) MergedEvent(journal store.MergeJournal) (string, []byte, error) {
	started, err := time.Parse(time.RFC3339, journal.Started)
	if err != nil {
		return "", nil, fmt.Errorf("the merge's start %q: %w", journal.Started, err)
	}
	e := Event{Time: started, Run: Human, Agent: Human, Kind: ProjectMerged, Project: journal.Target, Data: ProjectMergedData{Source: journal.Source, Key: journal.SourceKey}}
	line, err := e.MarshalLine()
	return FileName(started), line, err
}

// carry splits target and source into lines, renames the source's and
// leaves out each one the target has, as many times as it has it.
func carry(target, source []byte, rename func([]byte) []byte) (kept, added [][]byte) {
	kept = splitLines(target)
	have := map[string]int{}
	for _, line := range kept {
		have[string(line)]++
	}
	for _, line := range splitLines(source) {
		line = rename(line)
		if have[string(line)] > 0 {
			have[string(line)]--
			continue
		}
		added = append(added, line)
	}
	return kept, added
}

func splitLines(data []byte) [][]byte {
	var out [][]byte
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 {
			out = append(out, line)
		}
	}
	return out
}

func appendLine(out, line []byte) []byte { return append(append(out, line...), '\n') }

type timedLine struct {
	line []byte
	at   time.Time
}

// timed dates each line by its envelope's time, an unreadable one by the
// line before it.
func timed(lines [][]byte) []timedLine {
	out := make([]timedLine, 0, len(lines))
	var last time.Time
	for _, line := range lines {
		var env envelope
		if json.Unmarshal(line, &env) == nil {
			if ts, err := time.Parse(time.RFC3339Nano, env.TS); err == nil {
				last = ts
			}
		}
		out = append(out, timedLine{line: line, at: last})
	}
	return out
}

// renameEvent records an event of project from as project to's, and a
// claim's home in from as to; any other line is kept as it is.
func renameEvent(line []byte, from, to string) []byte {
	var env envelope
	if json.Unmarshal(line, &env) != nil || env.Project != from {
		return line
	}
	env.Project = to
	if env.Kind == Claim {
		var data TicketData
		if json.Unmarshal(env.Data, &data) == nil && data.Home == from {
			data.Home = to
			if raw, err := json.Marshal(data); err == nil {
				env.Data = raw
			}
		}
	}
	renamed, err := json.Marshal(env)
	if err != nil {
		return line
	}
	return renamed
}

// renameEntry makes an inbox entry naming a ticket in project from name
// it in to; any other line is kept as it is.
func renameEntry(line []byte, from, to string) []byte {
	var l inboxLine
	if json.Unmarshal(line, &l) != nil || l.ID == "" || l.Project != from {
		return line
	}
	l.Project = to
	renamed, err := json.Marshal(l)
	if err != nil {
		return line
	}
	return renamed
}
