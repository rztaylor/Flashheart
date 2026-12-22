package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// testHistory stands in for events.History, whose formats store does
// not know: lines are JSON objects ordered by "ts" and naming their
// project in "project"; activity state is a JSON object whose keys are
// combined, the target's winning.
type testHistory struct{}

func splitLines(data []byte) []string {
	var out []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// carried renames source's lines and leaves out those target has, as
// many times as it has them.
func carried(target, source []byte, from, to string) (kept, added []string) {
	kept = splitLines(target)
	have := map[string]int{}
	for _, line := range kept {
		have[line]++
	}
	for _, line := range splitLines(source) {
		line = strings.ReplaceAll(line, `"project":"`+from+`"`, `"project":"`+to+`"`)
		if have[line] > 0 {
			have[line]--
			continue
		}
		added = append(added, line)
	}
	return kept, added
}

func joined(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

func (testHistory) MergeEvents(target, source []byte, from, to string) ([]byte, error) {
	kept, added := carried(target, source, from, to)
	all := append(kept, added...)
	ts := func(line string) string {
		var envelope struct{ TS string }
		_ = json.Unmarshal([]byte(line), &envelope)
		return envelope.TS
	}
	sort.SliceStable(all, func(i, j int) bool { return ts(all[i]) < ts(all[j]) })
	return joined(all), nil
}

func (testHistory) MergeInbox(target, source []byte, from, to string) ([]byte, error) {
	kept, added := carried(target, source, from, to)
	return joined(append(kept, added...)), nil
}

func (testHistory) CombineActivity(target, source []byte) ([]byte, error) {
	var combined, other map[string]any
	if err := errors.Join(json.Unmarshal(target, &combined), json.Unmarshal(source, &other)); err != nil {
		return nil, err
	}
	for key, value := range other {
		if _, ok := combined[key]; !ok {
			combined[key] = value
		}
	}
	return json.Marshal(combined)
}

func (testHistory) MergedEvent(journal MergeJournal) (string, []byte, error) {
	started, err := time.Parse(time.RFC3339, journal.Started)
	if err != nil {
		return "", nil, err
	}
	line := `{"ts":"` + journal.Started + `","kind":"project.merged","project":"` + journal.Target + `","source":"` + journal.Source + `"}` + "\n"
	return started.Format("2006-01-02") + ".jsonl", []byte(line), nil
}

func event(ts, project, what string) string {
	return `{"ts":"2026-10-05T` + ts + `Z","project":"` + project + `","what":"` + what + `"}`
}

// putHistory gives com and ccp event logs sharing a day, activity state
// and inboxes for a session in both (claude--s1), and a session's inbox
// left in the old answers/ location.
func putHistory(t *testing.T, root string) {
	t.Helper()
	put := func(name string, lines ...string) {
		write(t, filepath.Join(root, filepath.FromSlash(name)), strings.Join(lines, "\n")+"\n")
	}
	put("com/.flashheart/events/2026-10-05.jsonl", event("10:00:00.000", "com", "a"), event("12:00:00.000", "com", "c"))
	put("ccp/.flashheart/events/2026-10-05.jsonl", event("11:00:00.000", "ccp", "b"), event("13:00:00.000", "ccp", "d"))
	put("ccp/.flashheart/events/2026-10-04.jsonl", `{"ts":"2026-10-04T09:00:00.000Z","project":"ccp","what":"z"}`)
	put("com/.flashheart/activity/claude--s1.json", `{"claude:s1":"com"}`)
	put("ccp/.flashheart/activity/claude--s1.json", `{"claude:s1":"ccp","claude:s1/agent-1":"ccp"}`)
	put("ccp/.flashheart/activity/claude--s2.json", `{"claude:s2":"ccp"}`)
	put("com/.flashheart/inbox/claude--s1.jsonl", `{"id":"q-1","project":"com"}`)
	put("ccp/.flashheart/inbox/claude--s1.jsonl", `{"id":"c-1","project":"ccp"}`)
	put("ccp/.flashheart/inbox/claude--s2.jsonl", `{"id":"c-2","project":"ccp"}`)
	put("ccp/.flashheart/answers/claude--s2.jsonl", `{"id":"q-old"}`)
}

func TestMergeProjectCarriesTheHistory(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	merge(t, s)
	got := rootFiles(t, root)
	for name, want := range map[string]string{
		// Both projects' events of a day, in time order, the source's
		// recorded as the target's.
		"com/.flashheart/events/2026-10-05.jsonl": strings.Join([]string{
			event("10:00:00.000", "com", "a"), event("11:00:00.000", "com", "b"),
			event("12:00:00.000", "com", "c"), event("13:00:00.000", "com", "d"),
			`{"ts":"2026-10-05T14:12:09Z","kind":"project.merged","project":"com","source":"ccp"}`,
		}, "\n") + "\n",
		"com/.flashheart/events/2026-10-04.jsonl": `{"ts":"2026-10-04T09:00:00.000Z","project":"com","what":"z"}` + "\n",
		// A session in both keeps both, combined.
		"com/.flashheart/activity/claude--s1.json": `{"claude:s1":"com","claude:s1/agent-1":"ccp"}`,
		"com/.flashheart/activity/claude--s2.json": `{"claude:s2":"ccp"}` + "\n",
		// Inboxes: the target's entries first; the old location first.
		"com/.flashheart/inbox/claude--s1.jsonl": `{"id":"q-1","project":"com"}` + "\n" + `{"id":"c-1","project":"com"}` + "\n",
		"com/.flashheart/inbox/claude--s2.jsonl": `{"id":"q-old"}` + "\n" + `{"id":"c-2","project":"com"}` + "\n",
	} {
		if got[name] != want {
			t.Errorf("%s =\n%s\nwant\n%s", name, got[name], want)
		}
	}
	for name := range got {
		if strings.HasPrefix(name, "ccp/") || strings.HasPrefix(name, "com/.flashheart/answers/") {
			t.Errorf("%s is left", name)
		}
	}
}

// A store without a history refuses to merge, writing nothing, rather
// than lose the source's log.
func TestMergeProjectNeedsAHistory(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	before := rootFiles(t, root)
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MergeProject("ccp", "com", plan.Token, nil, nil); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("err = %v", err)
	}
	if got := rootFiles(t, root); len(got) != len(before) {
		t.Error("a merge without a history wrote files")
	}
}

// A journal an older build wrote, which did not know the history steps,
// runs them on resume.
func TestAResumeRunsHistoryStepsAnOlderJournalLacks(t *testing.T) {
	t.Parallel()

	s, clean := mergeStore(t)
	merge(t, s)
	want := rootFiles(t, clean)

	s, root := mergeStore(t)
	crash := errors.New("crash")
	s.mergeFault = func(at string) error {
		if at == "step preferences" {
			return crash
		}
		return nil
	}
	plan, _ := s.PlanProjectMerge("ccp", "com", nil)
	if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); !errors.Is(err, crash) {
		t.Fatalf("err = %v", err)
	}
	journal, err := s.readMergeJournal()
	if err != nil {
		t.Fatal(err)
	}
	journal.Done = []string{mergeStepRenames, mergeStepProject, mergeStepTickets, mergeStepWorkstreams, mergeStepPreferences}
	if err := s.writeMergeJournal(journal); err != nil {
		t.Fatal(err)
	}
	s.mergeFault = nil
	if _, err := s.ResumeMerge(testHistory{}); err != nil {
		t.Fatal(err)
	}
	if got := rootFiles(t, root); !mapsEqual(got, want) {
		t.Errorf("resumed board differs:\n%v\nwant\n%v", got, want)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if other, ok := b[key]; !ok || other != value {
			return false
		}
	}
	return true
}

// Events a session appended to the source after a crash, before the
// resume, are carried too, and those already carried are not carried
// again.
func TestAResumeCarriesEventsAppendedAfterTheCrash(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	crash := errors.New("crash")
	s.mergeFault = func(at string) error {
		if at == "event 2026-10-05.jsonl" {
			return crash
		}
		return nil
	}
	plan, _ := s.PlanProjectMerge("ccp", "com", nil)
	if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); !errors.Is(err, crash) {
		t.Fatalf("err = %v", err)
	}
	if err := s.AppendEventLines("ccp", "2026-10-05.jsonl", []byte(event("13:30:00.000", "ccp", "e")+"\n")); err != nil {
		t.Fatal(err)
	}
	s.mergeFault = nil
	if _, err := s.ResumeMerge(testHistory{}); err != nil {
		t.Fatal(err)
	}
	got := splitLines([]byte(readText(t, filepath.Join(root, "com", ".flashheart", "events", "2026-10-05.jsonl"))))
	want := []string{
		event("10:00:00.000", "com", "a"), event("11:00:00.000", "com", "b"), event("12:00:00.000", "com", "c"),
		event("13:00:00.000", "com", "d"), event("13:30:00.000", "com", "e"),
		`{"ts":"2026-10-05T14:12:09Z","kind":"project.merged","project":"com","source":"ccp"}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("events =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A writer that waited for the source's lock while the merge ran finds
// the project gone and writes nothing: no source folder comes back.
func TestAnAppendToAMergedSourceWritesNothing(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	merge(t, s)
	if err := s.AppendEventLines("ccp", "2026-10-05.jsonl", []byte(event("15:00:00.000", "ccp", "late")+"\n")); err == nil {
		t.Error("an append to the merged source went ahead")
	}
	if err := s.AppendInbox("ccp", "claude:s9", []byte(`{"id":"q-9"}`+"\n")); err == nil {
		t.Error("an inbox append to the merged source went ahead")
	}
	if _, err := os.Lstat(filepath.Join(root, "ccp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("source folder: %v", err)
	}
	if data := readText(t, filepath.Join(root, "com", ".flashheart", "events", "2026-10-05.jsonl")); bytes.Contains([]byte(data), []byte("late")) {
		t.Error("the late event reached the target")
	}
}

// A merge cut short after it wrote a session's inbox to the target but
// before it removed the source's copy leaves the inboxes of both
// projects untaken until the merge is finished: a session taking its
// entries from the target in between would have them added again by the
// resume and see them twice (FH-211). Once finished, each is taken once.
func TestAnInboxIsNotTakenWhileAMergeIsUnfinished(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	crash := errors.New("crash")
	s.mergeFault = func(at string) error {
		if at == "inbox claude--s1.jsonl" {
			return crash
		}
		return nil
	}
	plan, _ := s.PlanProjectMerge("ccp", "com", nil)
	if _, err := s.MergeProject("ccp", "com", plan.Token, nil, testHistory{}); !errors.Is(err, crash) {
		t.Fatalf("err = %v", err)
	}
	for _, project := range []string{"com", "ccp"} {
		if taken, err := s.TakeInbox(project, "claude--s1", nil); !errors.Is(err, ErrMergeUnfinished) || taken != nil {
			t.Errorf("TakeInbox(%s) during the merge = %q, %v", project, taken, err)
		}
	}
	if taken, err := s.TakeLegacyInbox("ccp", "claude--s2", nil); !errors.Is(err, ErrMergeUnfinished) || taken != nil {
		t.Errorf("TakeLegacyInbox(ccp) during the merge = %q, %v", taken, err)
	}
	// A project the merge does not touch is taken as ever.
	write(t, filepath.Join(root, "other", ".flashheart", "inbox", "claude--s9.jsonl"), `{"id":"x-1"}`+"\n")
	write(t, filepath.Join(root, "other", "project.yaml"), "name: other\n")
	if taken, err := s.TakeInbox("other", "claude--s9", nil); err != nil || len(taken) == 0 {
		t.Errorf("TakeInbox(other) = %q, %v", taken, err)
	}
	s.mergeFault = nil
	if _, err := s.ResumeMerge(testHistory{}); err != nil {
		t.Fatal(err)
	}
	taken, err := s.TakeInbox("com", "claude--s1", nil)
	if got := splitLines(taken); err != nil || !slices.Equal(got, []string{`{"id":"q-1","project":"com"}`, `{"id":"c-1","project":"com"}`}) {
		t.Errorf("TakeInbox(com) after the resume = %q, %v", got, err)
	}
}
