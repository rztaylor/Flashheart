package index

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/runs"
	"github.com/rztaylor/flashheart/internal/store"
)

// runsBoard is a temporary root with project alpha (key AL), an in-progress
// ticket on branch feature/x, and an index over it with a fake clock.
func runsBoard(t *testing.T) (*Index, *events.Log, *fakeClock, string) {
	t.Helper()
	root, s := runsRoot(t)
	log := events.New(s)
	clock := &fakeClock{now: time.Date(2026, 10, 5, 14, 0, 0, 0, time.UTC)}
	return New(s, Options{MaxAge: time.Hour, Now: clock.Now, Events: log, Runs: runs.DefaultSettings()}), log, clock, root
}

// runsRoot is runsBoard's temporary root, with its store open.
func runsRoot(t *testing.T) (string, *store.Store) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "alpha", "tickets", "AL-3-card-panel")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "project.yaml"), []byte("key: AL\nnext_id: 4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ticket := "---\nid: AL-3\nstatus: in-progress\ntype: feature\npriority: high\ncreated: 2026-10-01\nbranch: feature/x\n---\n# Card panel\n"
	if err := os.WriteFile(filepath.Join(dir, "AL-3-card-panel.md"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return root, s
}

func appendEvent(t *testing.T, log *events.Log, at time.Time, kind events.Kind, data any) {
	t.Helper()
	if err := log.Append(events.Event{Time: at, Run: "claude:s1", Agent: "claude", Kind: kind, Project: "alpha", Data: data}); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotDerivesRunsFromTheEventLog(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	empty, err := index.Rebuild()
	if err != nil || len(empty.Runs) != 0 {
		t.Fatalf("empty = %+v, %v", empty.Runs, err)
	}

	now := clock.now
	appendEvent(t, log, now.Add(-time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession, Branch: "feature/x", Worktree: "/src/alpha"})
	appendEvent(t, log, now.Add(-time.Minute), events.TurnStart, events.TurnStartData{})
	working, _ := index.Rebuild()
	if working.Revision == empty.Revision || len(working.Runs) != 1 {
		t.Fatalf("after events: revision %d → %d, runs %d", empty.Revision, working.Revision, len(working.Runs))
	}
	run := working.Runs[0]
	if run.State != runs.Working || run.Link != (runs.Link{Ticket: "AL-3", By: runs.LinkBranch}) || run.Project != "alpha" {
		t.Fatalf("run = %+v", run)
	}
	if live, ok := working.TicketRun("AL-3"); !ok || live.ID != "claude:s1" {
		t.Fatalf("TicketRun = %+v, %v", live, ok)
	}
	if got := working.TicketRuns("AL-3"); len(got) != 1 {
		t.Fatalf("TicketRuns = %d", len(got))
	}

	// The clock alone moves a run to Quiet, and the revision with it.
	clock.now = now.Add(15 * time.Minute)
	quiet, _ := index.Rebuild()
	if quiet.Revision == working.Revision || quiet.Runs[0].State != runs.Quiet {
		t.Fatalf("after quiet: revision %d, state %s", quiet.Revision, quiet.Runs[0].State)
	}
	same, _ := index.Rebuild()
	if same.Revision != quiet.Revision {
		t.Fatal("revision moved with nothing changed")
	}

	// Only new lines are read on later rebuilds.
	appendEvent(t, log, clock.now, events.PermissionRequested, events.PermissionData{Tool: "Bash"})
	needs, _ := index.Rebuild()
	if needs.Runs[0].State != runs.NeedsYou || needs.Runs[0].Permission != "Bash" {
		t.Fatalf("needs you = %+v", needs.Runs[0])
	}
	if counts := needs.RunCounts("alpha"); counts.NeedsYou != 1 || counts.Live != 1 {
		t.Fatalf("counts = %+v", counts)
	}
	if counts := needs.RunCounts(""); counts.NeedsYou != 1 {
		t.Fatalf("all counts = %+v", counts)
	}
	// An ended run is no ticket's live run.
	appendEvent(t, log, clock.now, events.RunEnd, events.RunEndData{})
	ended, _ := index.Rebuild()
	if _, ok := ended.TicketRun("AL-3"); ok {
		t.Fatal("ended run is still live on the ticket")
	}
	if len(ended.TicketRuns("AL-3")) != 1 {
		t.Fatal("ended run left the ticket's history")
	}
}

func TestOldEventFilesAreNotLoaded(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	appendEvent(t, log, clock.now.Add(-4*24*time.Hour), events.RunStart, events.RunStartData{Kind: events.KindSession})
	appendEvent(t, log, clock.now.Add(-time.Hour), events.TurnStart, events.TurnStartData{})
	snapshot, _ := index.Rebuild()
	if len(snapshot.Runs) != 1 || !snapshot.Runs[0].Started.Equal(clock.now.Add(-time.Hour)) {
		t.Fatalf("runs = %+v", snapshot.Runs)
	}
}

func TestWatchSeesAppendedEvents(t *testing.T) {
	t.Parallel()

	index, log, clock, root := runsBoard(t)
	appendEvent(t, log, clock.now, events.RunStart, events.RunStartData{Kind: events.KindSession})
	watch(t, index, root)
	before, _ := index.Current()

	appendEvent(t, log, clock.now, events.TurnStart, events.TurnStartData{})
	waitCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if revision := index.Wait(waitCtx, before.Revision); revision <= before.Revision {
		t.Fatal("appending an event did not move the revision")
	}
	snapshot, _ := index.Current()
	if snapshot.Runs[0].State != runs.Working {
		t.Fatalf("state = %s", snapshot.Runs[0].State)
	}
}

// A new UTC day starts the fold again from the window: recent runs stay,
// and nothing is counted twice.
func TestTrackerRollsOverAtMidnight(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	appendEvent(t, log, clock.now, events.RunStart, events.RunStartData{Kind: events.KindSession})
	appendEvent(t, log, clock.now, events.ToolUsed, events.ToolData{Tool: "Edit", OK: true, Path: "a.ts"})
	first, _ := index.Rebuild()
	if len(first.Runs) != 1 || first.Runs[0].Tools != 1 {
		t.Fatalf("day one runs = %+v", first.Runs)
	}
	clock.now = clock.now.Add(11 * time.Hour) // past midnight UTC
	appendEvent(t, log, clock.now, events.ToolUsed, events.ToolData{Tool: "Read", OK: true})
	next, _ := index.Rebuild()
	if len(next.Runs) != 1 || next.Runs[0].Tools != 2 || next.Runs[0].Edits != 1 {
		t.Fatalf("after midnight runs = %+v", next.Runs)
	}
}

// A session working in alpha that claims a ticket in beta is one run: its
// activity at home keeps the beta ticket's live badge current (FH-8).
func TestARunSpanningProjectsIsOneRun(t *testing.T) {
	t.Parallel()

	index, log, clock, root := runsBoard(t)
	dir := filepath.Join(root, "beta", "tickets", "BE-1-hello")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta", "project.yaml"), []byte("key: BE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "BE-1-hello.md"), []byte("---\nid: BE-1\nstatus: in-progress\ntype: feature\npriority: low\ncreated: 2026-10-01\n---\n# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := clock.now
	appendEvent(t, log, now.Add(-50*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession, Worktree: "/src/alpha"})
	if err := log.Append(events.Event{Time: now.Add(-45 * time.Minute), Run: "claude:s1", Agent: "claude", Kind: events.Claim, Project: "beta", Data: events.TicketData{Ticket: "BE-1"}}); err != nil {
		t.Fatal(err)
	}
	appendEvent(t, log, now.Add(-time.Minute), events.TurnStart, events.TurnStartData{})
	snapshot, err := index.Rebuild()
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Runs) != 1 {
		t.Fatalf("runs = %d, want the one session: %+v", len(snapshot.Runs), snapshot.Runs)
	}
	live, ok := snapshot.TicketRun("BE-1")
	if !ok || live.State != runs.Working || live.Project != "alpha" || !live.LastActivity.Equal(now.Add(-time.Minute)) {
		t.Fatalf("BE-1's run = %+v, %v", live, ok)
	}
}

// A question from a run that has ended stays open and answerable on its
// ticket, marked as waiting for the session to resume (FH-8, RUN-8).
func TestQuestionsOfEndedRunsWaitForTheSession(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	now := clock.now
	appendEvent(t, log, now.Add(-5*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession})
	appendEvent(t, log, now.Add(-4*time.Minute), events.QuestionAsked, events.QuestionData{ID: "q-1", Ticket: "AL-3", Kind: "question", Text: "Which?"})
	live, _ := index.Rebuild()
	if got := live.Questions("AL-3"); len(got) != 1 || got[0].SessionEnded {
		t.Fatalf("live questions = %+v", got)
	}
	appendEvent(t, log, now.Add(-time.Minute), events.RunEnd, events.RunEndData{Reason: "other"})
	ended, _ := index.Rebuild()
	got := ended.Questions("AL-3")
	if len(got) != 1 || !got[0].SessionEnded {
		t.Fatalf("questions of an ended run = %+v", got)
	}
	if q, run, ok := ended.Question("q-1"); !ok || run.State != runs.Ended || q.ID != "q-1" {
		t.Fatalf("Question = %+v %+v %v", q, run, ok)
	}
}

// New events in time order are applied to the folded runs as they arrive;
// only an event older than the last applied one refolds the window (FH-8
// review: a full refold per event stalls serve at NFR-1 volume).
func TestNewEventsFoldIncrementally(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	now := clock.now
	appendEvent(t, log, now.Add(-5*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession})
	if _, err := index.Rebuild(); err != nil {
		t.Fatal(err)
	}
	base := index.events.refolds
	appendEvent(t, log, now.Add(-4*time.Minute), events.TurnStart, events.TurnStartData{})
	working, _ := index.Rebuild()
	if index.events.refolds != base || working.Runs[0].State != runs.Working {
		t.Fatalf("in-order append: refolds %d → %d, state %s", base, index.events.refolds, working.Runs[0].State)
	}
	// An event stamped before the last one (another writer's clock) refolds.
	appendEvent(t, log, now.Add(-10*time.Minute), events.ToolUsed, events.ToolData{Tool: "Edit", OK: true, Path: "a.go"})
	late, _ := index.Rebuild()
	if index.events.refolds != base+1 || late.Runs[0].Edits != 1 || late.Runs[0].State != runs.Working {
		t.Fatalf("late event: refolds %d, run %+v", index.events.refolds, late.Runs[0])
	}
}

// Runs that need you with no ticket on the board are counted apart: the
// board's Needs you filter cannot show them (FH-44). What the filter shows
// counts each card once: s1 and s3 both need you on AL-3 (FH-186).
func TestRunCountsNeedsYouWithoutATicket(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	now := clock.now
	add := func(run string, kind events.Kind, data any) {
		t.Helper()
		if err := log.Append(events.Event{Time: now.Add(-time.Minute), Run: run, Agent: "claude", Kind: kind, Project: "alpha", Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	// claude:s1 is linked to AL-3 by its branch. claude:s2 and claude:s3,
	// on main, are not, but s3's question is about AL-3, whose card shows
	// it; only s2 has nothing on the board.
	for _, run := range []string{"claude:s1", "claude:s2", "claude:s3"} {
		branch := "main"
		if run == "claude:s1" {
			branch = "feature/x"
		}
		add(run, events.RunStart, events.RunStartData{Kind: events.KindSession, Branch: branch, Worktree: "/src/alpha"})
		add(run, events.TurnStart, events.TurnStartData{})
		if run == "claude:s3" {
			add(run, events.QuestionAsked, events.QuestionData{ID: "q-1", Ticket: "AL-3", Kind: "question", Text: "Which?"})
			continue
		}
		add(run, events.PermissionRequested, events.PermissionData{Tool: "Bash"})
	}
	snapshot, err := index.Rebuild()
	if err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"", "alpha"} {
		if counts := snapshot.RunCounts(project); counts.NeedsYou != 3 || counts.NeedsYouUnticketed != 1 || counts.NeedsYouShown != 2 {
			t.Errorf("RunCounts(%q) = %+v, want 3 needing you, 1 of them without a ticket, 2 shown", project, counts)
		}
	}
}

// The human's latest board activity is known per project and across them,
// from the whole log, not only the runs' two-day window; answers count, an
// agent's ticket writes do not, and the human is no run (FH-49).
func TestSnapshotKnowsTheHumansLatestActivity(t *testing.T) {
	t.Parallel()

	index, log, clock, root := runsBoard(t)
	if err := os.MkdirAll(filepath.Join(root, "beta", "tickets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta", "project.yaml"), []byte("key: BE\nnext_id: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := clock.now
	if snapshot, _ := index.Rebuild(); func() bool { _, ok := snapshot.LatestHuman(""); return ok }() {
		t.Fatal("activity before any was recorded")
	}

	old := now.AddDate(0, 0, -5)
	answered := now.Add(-time.Hour)
	if err := log.Append(
		events.ByHuman(old, "alpha", events.TicketUpdated, events.TicketData{Ticket: "AL-3", Fields: []string{"priority"}}),
		events.Event{Time: now.Add(-30 * time.Minute), Run: "claude:s1", Agent: "claude", Kind: events.TicketMoved, Project: "alpha", Data: events.TicketData{Ticket: "AL-3", To: "review", By: "claude:s1"}},
		events.Event{Time: answered, Run: "claude:s2", Agent: "claude", Kind: events.QuestionAnswered, Project: "beta", Data: events.AnswerData{ID: "q-1", Answer: "Yes", By: "Robert"}},
	); err != nil {
		t.Fatal(err)
	}
	snapshot, err := index.Rebuild()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]events.HumanActivity{
		"alpha": {Time: old, Project: "alpha", Kind: events.TicketUpdated, Ticket: "AL-3"},
		"beta":  {Time: answered, Project: "beta", Kind: events.QuestionAnswered},
		"":      {Time: answered, Project: "beta", Kind: events.QuestionAnswered},
	}
	for project, activity := range want {
		if got, ok := snapshot.LatestHuman(project); !ok || got != activity {
			t.Errorf("LatestHuman(%q) = %+v, %v; want %+v", project, got, ok, activity)
		}
	}
	if _, ok := snapshot.LatestHuman("gamma"); ok {
		t.Error("activity in a project that has none")
	}
	for _, run := range snapshot.Runs {
		if run.ID == events.Human {
			t.Errorf("the human is a run: %+v", run)
		}
	}

	// New activity arrives incrementally, and is still found once it is older
	// than the runs' window.
	moved := now.Add(-time.Minute)
	if err := log.Append(events.ByHuman(moved, "alpha", events.TicketMoved, events.TicketData{Ticket: "AL-3", From: "in-progress", To: "review"})); err != nil {
		t.Fatal(err)
	}
	latest := events.HumanActivity{Time: moved, Project: "alpha", Kind: events.TicketMoved, Ticket: "AL-3"}
	snapshot, _ = index.Rebuild()
	if got, _ := snapshot.LatestHuman(""); got != latest {
		t.Errorf("after a move LatestHuman = %+v", got)
	}
	if got, _ := snapshot.LatestHuman("beta"); got != want["beta"] {
		t.Errorf("after a move beta = %+v", got)
	}
	clock.now = now.AddDate(0, 0, 3)
	snapshot, _ = index.Rebuild()
	if got, _ := snapshot.LatestHuman(""); got != latest {
		t.Errorf("three days on LatestHuman = %+v", got)
	}
}

// A ticket's holder is the live run whose claim on it is within its lease
// (agent-protocol §6): what a comment or change request may be sent to
// now (FH-126, FH-127). A run linked by branch alone, an ended run and a
// lapsed lease hold nothing.
// The runs a comment may be sent to now (FH-127) are the live claimants:
// the holding session, then its live subagents, which work under its
// claim; an ended subagent or one linked by branch alone is not one.
func TestClaimantsAreTheHolderAndItsLiveSubagents(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	now := clock.now
	as := func(run string, at time.Time, kind events.Kind, data any) {
		t.Helper()
		if err := log.Append(events.Event{Time: at, Run: run, Agent: "claude", Kind: kind, Project: "alpha", Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	as("claude:s1", now.Add(-20*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession})
	snapshot, _ := index.Rebuild()
	if list := snapshot.Claimants("AL-3"); len(list) != 0 {
		t.Fatalf("an unclaimed ticket has claimants %+v", list)
	}
	as("claude:s1", now.Add(-10*time.Minute), events.Claim, events.TicketData{Ticket: "AL-3", Home: "alpha"})
	as("claude:s1/a1", now.Add(-5*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSubagent, Parent: "claude:s1"})
	as("claude:s1/a2", now.Add(-5*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSubagent, Parent: "claude:s1"})
	as("claude:s1/a2", now.Add(-4*time.Minute), events.RunEnd, events.RunEndData{Reason: "done"})
	snapshot, _ = index.Rebuild()
	var ids []string
	for _, run := range snapshot.Claimants("AL-3") {
		ids = append(ids, run.ID)
	}
	if !slices.Equal(ids, []string{"claude:s1", "claude:s1/a1"}) {
		t.Errorf("claimants = %v", ids)
	}
	if holder, _ := snapshot.Holder("AL-3"); holder.ID != "claude:s1" {
		t.Errorf("holder = %s", holder.ID)
	}
	as("claude:s1", now.Add(-time.Minute), events.RunEnd, events.RunEndData{Reason: "other"})
	snapshot, _ = index.Rebuild()
	if list := snapshot.Claimants("AL-3"); len(list) != 0 {
		t.Errorf("an ended session has claimants %+v", list)
	}
}

func TestHolderIsTheLiveClaimant(t *testing.T) {
	t.Parallel()

	index, log, clock, _ := runsBoard(t)
	now := clock.now
	appendEvent(t, log, now.Add(-20*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession, Branch: "feature/x"})
	snapshot, _ := index.Rebuild()
	if _, ok := snapshot.Holder("AL-3"); ok {
		t.Fatal("a run linked by branch holds the ticket")
	}
	appendEvent(t, log, now.Add(-10*time.Minute), events.Claim, events.TicketData{Ticket: "AL-3", Home: "alpha"})
	snapshot, _ = index.Rebuild()
	holder, ok := snapshot.Holder("AL-3")
	if !ok || holder.ID != "claude:s1" || holder.Project != "alpha" {
		t.Fatalf("holder = %+v, %v", holder, ok)
	}
	if _, ok := snapshot.Holder("AL-1"); ok {
		t.Error("an unclaimed ticket has a holder")
	}
	clock.now = now.Add(40 * time.Minute)
	snapshot, _ = index.Rebuild()
	if _, ok := snapshot.Holder("AL-3"); ok {
		t.Error("a lapsed lease holds the ticket")
	}
	clock.now = now
	appendEvent(t, log, now.Add(-time.Minute), events.RunEnd, events.RunEndData{Reason: "other"})
	snapshot, _ = index.Rebuild()
	if _, ok := snapshot.Holder("AL-3"); ok {
		t.Error("an ended run holds the ticket")
	}
}

// A project merged into another while serve runs (FH-206) rewrites the
// target's day files with the source's events in time order and removes
// the source: the index reads both logs again, so the source's run is
// one run, in the target, counted once.
func TestTheIndexRereadsTheLogsAfterAMerge(t *testing.T) {
	t.Parallel()

	index, log, clock, root := runsBoard(t)
	if err := os.MkdirAll(filepath.Join(root, "beta", "tickets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta", "project.yaml"), []byte("key: BE\nnext_id: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := clock.now
	appendEvent(t, log, now.Add(-30*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession})
	appendEvent(t, log, now.Add(-10*time.Minute), events.ToolUsed, events.ToolData{Tool: "Edit", OK: true, Path: "a.go"})
	other := func(at time.Time, kind events.Kind, data any) {
		if err := log.Append(events.Event{Time: at, Run: "codex:s2", Agent: "codex", Kind: kind, Project: "beta", Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	other(now.Add(-20*time.Minute), events.RunStart, events.RunStartData{Kind: events.KindSession})
	other(now.Add(-15*time.Minute), events.ToolUsed, events.ToolData{Tool: "Edit", OK: true, Path: "b.go"})
	if before, _ := index.Rebuild(); len(before.Runs) != 2 {
		t.Fatalf("runs before = %+v", before.Runs)
	}

	s, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	plan, err := s.PlanProjectMerge("beta", "alpha", nil)
	if err != nil || plan.Refused() {
		t.Fatalf("plan = %+v, %v", plan.Refusals, err)
	}
	if _, err := s.MergeProject("beta", "alpha", plan.Token, nil, events.History{}); err != nil {
		t.Fatal(err)
	}
	after, err := index.Rebuild()
	if err != nil {
		t.Fatal(err)
	}
	var summary []string
	for _, r := range after.Runs {
		summary = append(summary, r.ID+" "+r.Project+" "+string(rune('0'+r.Edits)))
	}
	slices.Sort(summary)
	if want := []string{"claude:s1 alpha 1", "codex:s2 alpha 1"}; !slices.Equal(summary, want) {
		t.Errorf("runs after the merge = %q, want %q", summary, want)
	}
}

// A session homed in a project merged since, whose claim sits in a third
// project's log naming the merged project as home, is shown in the
// project it joined (FH-211).
func TestARunHomedInAMergedProjectShowsTheProjectItJoined(t *testing.T) {
	t.Parallel()

	index, log, clock, root := runsBoard(t)
	for name, yaml := range map[string]string{"beta": "key: BE\nnext_id: 1\n", "gamma": "key: GA\nnext_id: 1\n"} {
		if err := os.MkdirAll(filepath.Join(root, name, "tickets"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "project.yaml"), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Append(events.Event{Time: clock.now.Add(-10 * time.Minute), Run: "codex:s3", Agent: "codex", Kind: events.Claim, Project: "gamma", Data: events.TicketData{Ticket: "GA-1", Home: "beta"}}); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	plan, err := s.PlanProjectMerge("beta", "alpha", nil)
	if err != nil || plan.Refused() {
		t.Fatalf("plan = %+v, %v", plan.Refusals, err)
	}
	if _, err := s.MergeProject("beta", "alpha", plan.Token, nil, events.History{}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := index.Rebuild()
	if err != nil {
		t.Fatal(err)
	}
	if run, ok := snapshot.Run("codex:s3"); !ok || run.Project != "alpha" {
		t.Errorf("run = %+v, %v, want it in alpha", run, ok)
	}
}
