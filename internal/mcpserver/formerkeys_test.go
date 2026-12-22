package mcpserver

import (
	"os"
	"path/filepath"
	"testing"
)

const legacyTicket = "---\nid: CCP-3\nstatus: backlog\ntype: feature\npriority: high\ncreated: 2026-10-01\n---\n\n# Legacy panel\n\n## Description\n\nFrom CCP.\n\n## Acceptance Criteria\n\n- [ ] Works\n"

// formerKeyEnv is demo with key COM that used to be CCP, holding CCP-3.
func formerKeyEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, "COM")
	write(t, filepath.Join(e.root, "demo", "project.yaml"), "key: COM\nformer_keys: [CCP]\nname: demo\nrepos:\n  - "+e.cwd+"\n")
	write(t, filepath.Join(e.root, "demo", "tickets", "CCP-3-legacy-panel", "CCP-3-legacy-panel.md"), legacyTicket)
	return e
}

// Every tool that takes a ticket id finds one numbered under the project's
// former key (FH-203).
func TestToolsFindTicketsUnderAFormerKey(t *testing.T) {
	t.Parallel()

	e := formerKeyEnv(t)
	e.startSession(session)
	shot := filepath.Join(t.TempDir(), "panel.png")
	if err := os.WriteFile(shot, png, 0o644); err != nil {
		t.Fatal(err)
	}
	contains(t, e.ok("get_ticket", map[string]any{"ticket": "CCP-3"}), "CCP-3", "Legacy panel")
	// A former key names the project too.
	contains(t, e.ok("list_tickets", map[string]any{"project": "CCP"}), "CCP-3")
	contains(t, e.ok("claim", map[string]any{"ticket": "CCP-3"}), "CCP-3")
	contains(t, e.ok("update_ticket", map[string]any{"ticket": "CCP-3", "check": []string{"1"}}), "CCP-3")
	contains(t, e.ok("checkpoint", map[string]any{"ticket": "CCP-3", "done": []string{"Panel"}, "next": []string{"Tests"}}), "CCP-3")
	contains(t, e.ok("attach", map[string]any{"ticket": "CCP-3", "path": shot, "caption": "Panel"}), "ok ticket=CCP-3")
	contains(t, e.ok("write_review", map[string]any{"ticket": "CCP-3", "markdown": "# Review: Legacy panel\n"}), "CCP-3")
	contains(t, e.ok("move", map[string]any{"ticket": "CCP-3", "to": "review"}), "CCP-3")
	contains(t, e.ok("claim", map[string]any{"ticket": "CCP-3"}), "CCP-3")
	contains(t, e.ok("release", map[string]any{"ticket": "CCP-3"}), "CCP-3")
	contains(t, e.file("CCP-3"), "- [x] Works")
	// New tickets use the current key.
	contains(t, e.ok("create_ticket", map[string]any{"type": "bug", "title": "New", "description": "x", "criteria": []string{"y"}, "priority": "low"}), "ok ticket=COM-1")
	// The former key is listed as in use for a project choosing one.
	write(t, filepath.Join(e.root, "fresh", "project.yaml"), "name: fresh\n")
	contains(t, e.ok("board_context", map[string]any{"project": "fresh"}), "Keys in use: CCP, COM.")
}
