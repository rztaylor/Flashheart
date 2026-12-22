package api

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"
)

// The board opens, moves, archives and restores a ticket numbered under
// its project's former key, and serves its files (FH-203).
func TestTicketsUnderAFormerKeyWorkOnTheBoard(t *testing.T) {
	t.Parallel()

	handler, root := writableAPI(t)
	writeFile(t, filepath.Join(root, "alpha", "project.yaml"), "key: AL\nnext_id: 9\nformer_keys: [OLD]\nname: Alpha\n")
	folder := filepath.Join(root, "alpha", "tickets", "OLD-50-legacy")
	writeFile(t, filepath.Join(folder, "OLD-50-legacy.md"), "---\nid: OLD-50\nstatus: backlog\ntype: feature\npriority: low\ncreated: 2026-10-01\n---\n\n# Legacy\n")
	writeFile(t, filepath.Join(folder, "files", "20261003T1000-shot.png"), "\x89PNG\r\n\x1a\n0000")
	writeFile(t, filepath.Join(folder, "files", "index.yaml"), "- file: 20261003T1000-shot.png\n  caption: Shot\n  kind: screenshot\n  added: 2026-10-03T10:00:00Z\n")

	var projects ProjectsResponse
	getJSON(t, handler, "/api/projects", http.StatusOK, &projects)
	for _, project := range projects.Projects {
		if project.Name == "alpha" && !slices.Equal(project.FormerKeys, []string{"OLD"}) {
			t.Errorf("alpha former keys = %q", project.FormerKeys)
		}
	}
	detail := ticketDetail(t, handler, "OLD-50")
	if len(detail.Warnings) != 0 {
		t.Errorf("warnings = %q", detail.Warnings)
	}
	send(t, handler, http.MethodPost, "/api/tickets/OLD-50/move", MoveRequest{Base: detail.Hash, To: "up-next"}, http.StatusOK, nil)
	if detail := ticketDetail(t, handler, "OLD-50"); detail.Column != "up-next" {
		t.Errorf("column = %q", detail.Column)
	}
	getJSON(t, handler, "/api/projects/alpha/tickets/OLD-50/files/20261003T1000-shot.png", http.StatusOK, nil)
	send(t, handler, http.MethodPost, "/api/tickets/OLD-50/archive", "", http.StatusOK, nil)
	getJSON(t, handler, "/api/tickets/OLD-50", http.StatusNotFound, nil)
	send(t, handler, http.MethodPost, "/api/tickets/OLD-50/unarchive", "", http.StatusOK, nil)
	ticketDetail(t, handler, "OLD-50")
}
