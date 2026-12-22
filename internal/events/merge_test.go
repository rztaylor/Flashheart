package events

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/store"
)

func marshalLines(t *testing.T, list ...Event) []byte {
	t.Helper()
	var out []byte
	for _, e := range list {
		line, err := e.MarshalLine()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, line...)
	}
	return out
}

func at(minutes int) time.Time { return t0.Add(time.Duration(minutes) * time.Minute) }

// A merged day file holds both projects' events in time order, each
// file's own order kept, the source's events recorded as the target's
// (a claim's home too) and its unreadable lines kept after the line
// before them; merging the source again changes nothing.
func TestHistoryMergesEventsInTimeOrder(t *testing.T) {
	t.Parallel()

	target := marshalLines(t,
		Event{Time: at(0), Run: "claude:t", Agent: "claude", Kind: TurnStart, Project: "com", Data: TurnStartData{Origin: OriginUser}},
		Event{Time: at(20), Run: "claude:t", Agent: "claude", Kind: TurnEnd, Project: "com", Data: TurnEndData{}},
	)
	source := marshalLines(t,
		Event{Time: at(10), Run: "claude:s", Agent: "claude", Kind: Claim, Project: "ccp", Data: TicketData{Ticket: "CCP-1", Home: "ccp"}},
	)
	source = append(source, "not json\n"...)
	source = append(source, marshalLines(t,
		Event{Time: at(30), Run: "claude:s", Agent: "claude", Kind: QuestionAsked, Project: "ccp", Data: QuestionData{ID: "q-1", Kind: QuestionKindQuestion, Text: "Which?"}},
	)...)

	merged, err := History{}.MergeEvents(target, source, "ccp", "com")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(merged), "\n"), "\n")
	if len(lines) != 5 || lines[2] != "not json" {
		t.Fatalf("merged =\n%s", merged)
	}
	var kinds []Kind
	for index, line := range lines {
		if index == 2 {
			continue
		}
		e, ok := parseLine([]byte(line))
		if !ok || e.Project != "com" {
			t.Fatalf("line %d = %s", index, line)
		}
		kinds = append(kinds, e.Kind)
		if e.Kind == Claim {
			var data TicketData
			_ = e.Decode(&data)
			if data.Home != "com" || data.Ticket != "CCP-1" {
				t.Errorf("claim = %+v", data)
			}
		}
	}
	if want := []Kind{TurnStart, Claim, TurnEnd, QuestionAsked}; !equalKinds(kinds, want) {
		t.Errorf("kinds = %v, want %v", kinds, want)
	}
	again, err := History{}.MergeEvents(merged, source, "ccp", "com")
	if err != nil || !bytes.Equal(again, merged) {
		t.Errorf("merging again =\n%s\nwant\n%s (%v)", again, merged, err)
	}
}

func equalKinds(a, b []Kind) bool {
	return strings.Join(kindStrings(a), ",") == strings.Join(kindStrings(b), ",")
}

func kindStrings(list []Kind) []string {
	out := make([]string, len(list))
	for index, kind := range list {
		out[index] = string(kind)
	}
	return out
}

// A day only the source has becomes the target's as it was but for the
// project each event names.
func TestHistoryMergesADayOnlyTheSourceHas(t *testing.T) {
	t.Parallel()

	source := marshalLines(t, Event{Time: at(0), Run: "codex:s", Agent: "codex", Kind: RunEnd, Project: "ccp", Data: RunEndData{Reason: "exit"}})
	merged, err := History{}.MergeEvents(nil, source, "ccp", "com")
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Replace(source, []byte(`"project":"ccp"`), []byte(`"project":"com"`), 1)
	if !bytes.Equal(merged, want) {
		t.Errorf("merged = %s, want %s", merged, want)
	}
}

// Inbox entries are appended after the target's, a comment on a source
// ticket naming the target as its project; an entry the target has
// already is not added again, and a line from before D54 is kept as it
// was.
func TestHistoryMergesInboxes(t *testing.T) {
	t.Parallel()

	entry := func(e Entry) string {
		data, err := json.Marshal(e.bound())
		if err != nil {
			t.Fatal(err)
		}
		return string(data) + "\n"
	}
	target := entry(Entry{Type: EntryAnswer, ID: "q-1", Run: "claude:s", Text: "Yes", By: "Robert"})
	legacy := `{"id":"q-old","run":"claude:s","answer":"Old","by":"Robert"}` + "\n"
	comment := Entry{Type: EntryComment, ID: "c-1", Run: "claude:s", Ticket: "CCP-1", Project: "ccp", Text: "Blue.", By: "Robert", Time: t0}
	elsewhere := entry(Entry{Type: EntryComment, ID: "c-2", Run: "claude:s", Ticket: "OPS-1", Project: "ops", Text: "Red.", By: "Robert"})
	source := legacy + entry(comment) + elsewhere

	merged, err := History{}.MergeInbox([]byte(target), []byte(source), "ccp", "com")
	if err != nil {
		t.Fatal(err)
	}
	renamed := comment
	renamed.Project = "com"
	if want := target + legacy + entry(renamed) + elsewhere; string(merged) != want {
		t.Errorf("merged =\n%s\nwant\n%s", merged, want)
	}
	again, err := History{}.MergeInbox(merged, []byte(source), "ccp", "com")
	if err != nil || !bytes.Equal(again, merged) {
		t.Errorf("merging again =\n%s (%v)", again, err)
	}
	if e, ok := parseEntry([]byte(strings.Split(string(merged), "\n")[1])); !ok || e.Text != "Old" {
		t.Errorf("legacy entry = %+v", e)
	}
}

// The merge is recorded once, as the human's: the same journal gives the
// same line, naming the source and its key, never its tickets.
func TestHistoryRecordsTheMerge(t *testing.T) {
	t.Parallel()

	journal := store.MergeJournal{Version: 1, Source: "ccp", Target: "com", SourceKey: "CCP", Started: "2026-10-05T14:12:09Z", Renames: map[string]string{"ui": "ccp-ui"}}
	file, line, err := History{}.MergedEvent(journal)
	if err != nil {
		t.Fatal(err)
	}
	_, again, _ := History{}.MergedEvent(journal)
	if file != "2026-10-05.jsonl" || !bytes.Equal(line, again) || !bytes.HasSuffix(line, []byte("\n")) {
		t.Fatalf("file %q line %s", file, line)
	}
	e, ok := parseLine(bytes.TrimSpace(line))
	if !ok || e.Kind != ProjectMerged || e.Run != Human || e.Agent != Human || e.Project != "com" || !e.Time.Equal(time.Date(2026, 10, 5, 14, 12, 9, 0, time.UTC)) {
		t.Fatalf("event = %+v from %s", e, line)
	}
	var data ProjectMergedData
	if err := e.Decode(&data); err != nil || data != (ProjectMergedData{Source: "ccp", Key: "CCP"}) {
		t.Errorf("data = %+v, %v", data, err)
	}
	if _, _, err := (History{}).MergedEvent(store.MergeJournal{Source: "ccp", Target: "com", Started: "yesterday"}); err == nil {
		t.Error("a journal without a time gave an event")
	}
}

// Activity state is combined by the function hooks gives; without one,
// the target's state is kept.
func TestHistoryCombinesActivityThroughHooks(t *testing.T) {
	t.Parallel()

	combined, err := History{Activity: func(target, source []byte) ([]byte, error) {
		return append(append(target, '+'), source...), nil
	}}.CombineActivity([]byte("t"), []byte("s"))
	if err != nil || string(combined) != "t+s" {
		t.Errorf("combined = %q, %v", combined, err)
	}
	if kept, err := (History{}).CombineActivity([]byte("t"), []byte("s")); err != nil || string(kept) != "t" {
		t.Errorf("kept = %q, %v", kept, err)
	}
}
