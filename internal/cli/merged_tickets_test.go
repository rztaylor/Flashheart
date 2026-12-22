package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/hooks"
	"github.com/rztaylor/flashheart/internal/livesessions"
	"github.com/rztaylor/flashheart/internal/mdfile"
	"github.com/rztaylor/flashheart/internal/runs"
	"github.com/rztaylor/flashheart/internal/store"
)

// mergedTicket is a fixture ticket's markdown.
func mergedTicket(id, status, title, extra string) string {
	return "---\nid: " + id + "\nstatus: " + status + "\ntype: feature\npriority: medium\ncreated: 2026-10-01\n" + extra +
		"---\n\n# " + title + "\n\n## Description\n\n" + title + ".\n\n## Acceptance Criteria\n\n- [ ] Works\n"
}

// screenshotIndex is a files index holding one screenshot.
func screenshotIndex(file, caption string) string {
	return "- file: " + file + "\n  caption: " + caption + "\n  kind: screenshot\n  run: claude:3f2a9c1e-0000-0000-0000-000000000000\n  added: 2026-10-03T10:00:00Z\n  sha256: placeholder\n"
}

var fixturePNG = []byte("\x89PNG\r\n\x1a\n0000")

// mergedFixture writes a root with three projects: com (COM-1, COM-2);
// ccp, whose repository is ccpRepo, with live CCP-1 (a screenshot, in
// workstream legacy-ui) and CCP-2, and archived CCP-4 (a screenshot); and
// other, whose OTH-1 depends on CCP-2.
func mergedFixture(t *testing.T) (root, ccpRepo string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, ccpRepo = filepath.Join(base, "board"), filepath.Join(base, "src", "ccp")
	mustWrite(t, filepath.Join(ccpRepo, ".git", "HEAD"), "ref: refs/heads/feature/legacy\n")

	mustWrite(t, filepath.Join(root, "com", "project.yaml"), "name: com\nkey: COM\n")
	mustWrite(t, filepath.Join(root, "com", "tickets", "COM-1-start", "COM-1-start.md"), mergedTicket("COM-1", "backlog", "Start", ""))
	mustWrite(t, filepath.Join(root, "com", "tickets", "COM-2-columns", "COM-2-columns.md"), mergedTicket("COM-2", "up-next", "Columns", ""))

	// CCP's next_id is past COM's, so a COM ticket created after the merge
	// shows which counter it used.
	mustWrite(t, filepath.Join(root, "ccp", "project.yaml"), "name: ccp\nkey: CCP\nnext_id: 9\nrepos:\n  - "+ccpRepo+"\n")
	panel := filepath.Join(root, "ccp", "tickets", "CCP-1-legacy-panel")
	mustWrite(t, filepath.Join(panel, "CCP-1-legacy-panel.md"), mergedTicket("CCP-1", "backlog", "Legacy panel", "workstream: legacy-ui\n"))
	mustWrite(t, filepath.Join(panel, "files", "index.yaml"), screenshotIndex("20261003T1000-panel.png", "Panel before"))
	mustWrite(t, filepath.Join(panel, "files", "20261003T1000-panel.png"), string(fixturePNG))
	mustWrite(t, filepath.Join(root, "ccp", "tickets", "CCP-2-export", "CCP-2-export.md"), mergedTicket("CCP-2", "up-next", "Export", ""))
	old := filepath.Join(root, "ccp", ".archive", "tickets", "CCP-4-old-export")
	mustWrite(t, filepath.Join(old, "CCP-4-old-export.md"), mergedTicket("CCP-4", "review", "Old export", ""))
	mustWrite(t, filepath.Join(old, "files", "index.yaml"), screenshotIndex("20261002T0900-export.png", "Old export dialog"))
	mustWrite(t, filepath.Join(old, "files", "20261002T0900-export.png"), string(fixturePNG))
	mustWrite(t, filepath.Join(root, "ccp", "workstreams", "legacy-ui.md"),
		"---\nslug: legacy-ui\nstatus: active\npriority: medium\ncreated: 2026-10-01\ntickets:\n  - CCP-1\ndepends-on-workstreams: []\ntags: []\n---\n\n# Legacy UI\n\n## Goal\n\nThe old panel.\n")

	mustWrite(t, filepath.Join(root, "other", "project.yaml"), "name: other\nkey: OTH\n")
	mustWrite(t, filepath.Join(root, "other", "tickets", "OTH-1-import", "OTH-1-import.md"), mergedTicket("OTH-1", "up-next", "Import", "depends-on: [CCP-2]\n"))
	return root, ccpRepo
}

// mergeThroughTheStore merges source into target as the board does: the
// preview and merge ask the event logs who is working (livesessions.For)
// and carry the source's history with the hooks' activity format.
func mergeThroughTheStore(t *testing.T, root, source, target string) {
	t.Helper()
	files, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	live := livesessions.For(files, events.New(files), runs.DefaultSettings(), time.Now)
	plan, err := files.PlanProjectMerge(source, target, live)
	if err != nil || plan.Refused() {
		t.Fatalf("merge preview: %+v, %v", plan.Refusals, err)
	}
	if _, err := files.MergeProject(source, target, plan.Token, live, events.History{Activity: hooks.CombineActivity}); err != nil {
		t.Fatalf("merge: %v", err)
	}
}

func mustContain(t *testing.T, label, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("%s missing %q:\n%s", label, part, text)
		}
	}
}

// TestMergedTicketsWorkNormally is the whole-system check after a real
// merge (FH-209): a session that worked in CCP's repository before CCP was
// merged into COM lands in COM afterwards, every tool that takes a ticket
// id works on a moved CCP ticket through the real hook and mcp commands,
// archived CCP tickets restore with their files, a third project's
// dependency on a CCP ticket follows it, and COM keeps its own numbering
// while CCP stays taken.
func TestMergedTicketsWorkNormally(t *testing.T) {
	t.Parallel()

	root, ccpRepo := mergedFixture(t)

	// A session worked in CCP before the merge, priming the hooks' cwd
	// cache with CCP, and ended.
	before := newClaudeSession(t, root, ccpRepo, "aaaaaaaa-0000-0000-0000-000000000001")
	before.start(t)
	before.prompt(t)
	before.end(t)

	mergeThroughTheStore(t, root, "ccp", "com")

	// A session started in CCP's repository is placed in COM.
	session := newClaudeSession(t, root, ccpRepo, "bbbbbbbb-0000-0000-0000-000000000002")
	session.start(t)
	session.prompt(t)

	// list_tickets and board_context in COM include the open CCP tickets,
	// not the archived one.
	listed := session.tool(t, "list_tickets", map[string]any{})
	mustContain(t, "list_tickets", listed, "COM-1", "COM-2", "CCP-1", "CCP-2")
	if strings.Contains(listed, "CCP-4") {
		t.Errorf("list_tickets lists archived CCP-4:\n%s", listed)
	}
	mustContain(t, "board_context", session.tool(t, "board_context", map[string]any{}), "project=com", "CCP-2")

	// Every tool that takes a ticket id works on moved CCP-1.
	shot := filepath.Join(t.TempDir(), "panel-after.png")
	if err := os.WriteFile(shot, fixturePNG, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get_ticket", map[string]any{"ticket": "CCP-1"}, "Legacy panel"},
		{"claim", map[string]any{"ticket": "CCP-1"}, "ok ticket=CCP-1 column=in-progress"},
		{"checkpoint", map[string]any{"ticket": "CCP-1", "done": []string{"Panel moved"}, "next": []string{"Polish"}}, "ok ticket=CCP-1 checkpoint"},
		{"update_ticket", map[string]any{"ticket": "CCP-1", "check": []string{"1"}}, "ok ticket=CCP-1"},
		{"attach", map[string]any{"ticket": "CCP-1", "path": shot, "caption": "Panel after"}, "ok ticket=CCP-1"},
		{"write_review", map[string]any{"ticket": "CCP-1", "markdown": "# Review: Legacy panel\n"}, "ok ticket=CCP-1"},
		{"release", map[string]any{"ticket": "CCP-1"}, "ok ticket=CCP-1"},
		{"move", map[string]any{"ticket": "CCP-1", "to": "review"}, "ok ticket=CCP-1 column=review"},
	} {
		mustContain(t, step.tool, session.tool(t, step.tool, step.args), step.want)
	}
	panel := filepath.Join(root, "com", "tickets", "CCP-1-legacy-panel")
	ticket, err := os.ReadFile(filepath.Join(panel, "CCP-1-legacy-panel.md"))
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "CCP-1", string(ticket), "status: review", "workstream: legacy-ui", "- [x] Works", "Polish")
	if _, err := os.Stat(filepath.Join(panel, "review.md")); err != nil {
		t.Errorf("CCP-1's review: %v", err)
	}
	index, err := os.ReadFile(filepath.Join(panel, "files", "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "CCP-1 files", string(index), "Panel before", "Panel after")

	files, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { files.Close() })

	// The screenshot from before the merge opens from COM, and archived
	// CCP-4 restores into COM with its own.
	open := func(folder, file string) {
		t.Helper()
		f, _, err := files.OpenAttachment("com", folder, file)
		if err != nil {
			t.Fatalf("open %s/%s in com: %v", folder, file, err)
		}
		f.Close()
	}
	open("CCP-1-legacy-panel", "20261003T1000-panel.png")
	if err := files.Unarchive("com", "CCP-4"); err != nil {
		t.Fatalf("restore CCP-4: %v", err)
	}
	open("CCP-4-old-export", "20261002T0900-export.png")
	mustContain(t, "CCP-4 after the restore", session.tool(t, "get_ticket", map[string]any{"ticket": "CCP-4"}), "Old export", "review", "20261002T0900-export.png")

	// OTH-1 waits for CCP-2 until it is done.
	mustContain(t, "OTH-1 before", session.tool(t, "get_ticket", map[string]any{"ticket": "OTH-1"}), "Blocked:", "CCP-2")
	if _, err := files.UpdateTicket("com", "CCP-2", store.Merge, func(data []byte) ([]byte, error) {
		return mdfile.SetScalar(data, "status", "done")
	}); err != nil {
		t.Fatalf("finish CCP-2: %v", err)
	}
	if out := session.tool(t, "get_ticket", map[string]any{"ticket": "OTH-1"}); strings.Contains(out, "Blocked:") {
		t.Errorf("OTH-1 is still blocked after CCP-2 is done:\n%s", out)
	}

	// A new COM ticket takes COM's next number, not CCP's.
	created := session.tool(t, "create_ticket", map[string]any{"type": "bug", "title": "After the merge", "description": "x", "criteria": []string{"y"}, "priority": "low"})
	mustContain(t, "create_ticket", created, "ok ticket=COM-3")

	// CCP stays COM's: a new project cannot take it, from the board or an
	// agent.
	freshRepo := filepath.Join(filepath.Dir(ccpRepo), "fresh")
	mustWrite(t, filepath.Join(freshRepo, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(root, "fresh", "project.yaml"), "name: fresh\nrepos:\n  - "+freshRepo+"\n")
	if err := files.SetProjectKey("fresh", "CCP"); !errors.Is(err, store.ErrKeyTaken) {
		t.Errorf("SetProjectKey(fresh, CCP) = %v, want ErrKeyTaken", err)
	}
	fresh := newHarness(t)
	fresh.env["CLAUDE_PROJECT_DIR"] = freshRepo
	out, failed := mcpResultWith(t, fresh.deps(), root, "claude-code", map[string]any{"name": "set_project_key", "arguments": map[string]any{"key": "CCP"}})
	if !failed || !strings.HasPrefix(out, "error key_taken:") {
		t.Errorf("set_project_key CCP in fresh = (failed %v) %s", failed, out)
	}

	session.end(t)

	// Nothing recreated CCP, and the session was recorded in COM.
	if _, err := os.Stat(filepath.Join(root, "ccp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ccp was recreated: %v", err)
	}
	var starts []string
	if err := events.New(files).Read("com", time.Time{}, func(e events.Event) {
		if e.Kind == events.RunStart {
			starts = append(starts, e.Run)
		}
	}); err != nil {
		t.Fatal(err)
	}
	mustContain(t, "com's run starts", strings.Join(starts, " "), before.run, session.run)
	if log, _ := os.ReadFile(filepath.Join(root, ".flashheart", "hook-errors.log")); len(log) > 0 {
		t.Fatalf("hook errors:\n%s", log)
	}
}
