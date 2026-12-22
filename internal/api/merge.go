package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/rztaylor/flashheart/internal/store"
)

// Merging one project into another (FH-207; board-format §Merging
// projects). GET /api/projects/{project}/merge?target=<name> is the
// preview: what moves, what is renamed, the keys the target will own, the
// files kept and where, or why it cannot be made, and the
// token the merge must carry. POST /api/projects/{project}/merge carries
// the target and that token; a board changed since is a conflict and a
// plan that is now refused is merge_refused, and neither writes anything.
// The store records the merge in the target's log by the person. Agents
// have no merge tool.

// ProjectMerge is the store's merge side.
type ProjectMerge interface {
	PlanProjectMerge(source, target string, live store.LiveSessions) (store.MergePlan, error)
	MergeProject(source, target, token string, live store.LiveSessions, history store.MergeHistory) (store.MergePlan, error)
}

// MergeTicketJSON is a ticket the merge moves.
type MergeTicketJSON struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Archived bool   `json:"archived"`
}

// MergeWorkstreamJSON is a workstream the merge moves: NewSlug is its slug
// in the target, Slug unless the target has one of that slug.
type MergeWorkstreamJSON struct {
	Slug    string `json:"slug"`
	NewSlug string `json:"newSlug"`
	Title   string `json:"title"`
}

// MergeRefusalJSON is one reason the merge cannot be made: a reason code
// (store.MergeRefusalReason) and the words for the person.
type MergeRefusalJSON struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// MergePlanJSON is GET /api/projects/{project}/merge?target=<name>.
type MergePlanJSON struct {
	Source            string                `json:"source"`
	Target            string                `json:"target"`
	SourceDisplayName string                `json:"sourceDisplayName"`
	TargetDisplayName string                `json:"targetDisplayName"`
	SourceKey         string                `json:"sourceKey"`
	TargetKey         string                `json:"targetKey"`
	LiveTickets       int                   `json:"liveTickets"`
	ArchivedTickets   int                   `json:"archivedTickets"`
	Tickets           []MergeTicketJSON     `json:"tickets"`
	Workstreams       []MergeWorkstreamJSON `json:"workstreams"`
	Repos             []string              `json:"repos"`
	FormerKeys        []string              `json:"formerKeys"`
	Keys              []string              `json:"keys"`
	// Image is the source's badge image file when the target takes it.
	Image string `json:"image"`
	// Kept are the source folder's other files, which move to KeptIn, a
	// folder relative to the board root ("" when there are none).
	Kept     []string           `json:"kept"`
	KeptIn   string             `json:"keptIn"`
	Warnings []string           `json:"warnings"`
	Refusals []MergeRefusalJSON `json:"refusals"`
	// Token is empty when there are refusals.
	Token string `json:"token"`
}

// MergeRequest is POST /api/projects/{project}/merge.
type MergeRequest struct {
	Target string `json:"target"`
	Token  string `json:"token"`
}

func (b boardAPI) registerMerge(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects/{project}/merge", b.mergePreview)
	mux.HandleFunc("POST /api/projects/{project}/merge", b.mergeProject)
}

// projectMerge returns the merge side, or answers 501 when this server
// cannot merge projects.
func (b boardAPI) projectMerge(w http.ResponseWriter) ProjectMerge {
	merge, ok := b.write.(ProjectMerge)
	if b.write == nil || !ok || b.mergeHistory == nil {
		writeError(w, http.StatusNotImplemented, "read_only", "This server does not merge projects")
		return nil
	}
	return merge
}

// mergeTarget checks the target's name before the store is asked.
func mergeTarget(w http.ResponseWriter, target string) bool {
	if !store.ValidProject(target) {
		writeError(w, http.StatusBadRequest, "invalid_input", "Choose the project to merge into")
		return false
	}
	return true
}

func mergePlanJSON(plan store.MergePlan) MergePlanJSON {
	response := MergePlanJSON{
		Source: plan.Source, Target: plan.Target,
		SourceDisplayName: plan.SourceDisplayName, TargetDisplayName: plan.TargetDisplayName,
		SourceKey: plan.SourceKey, TargetKey: plan.TargetKey,
		LiveTickets: plan.LiveTickets(), ArchivedTickets: plan.ArchivedTickets(),
		Tickets: []MergeTicketJSON{}, Workstreams: []MergeWorkstreamJSON{},
		Repos: nonNil(plan.Repos), FormerKeys: nonNil(plan.FormerKeys), Keys: nonNil(plan.Keys),
		Image: plan.Image, Kept: nonNil(plan.Kept), KeptIn: plan.KeptIn, Warnings: nonNil(plan.Warnings), Refusals: []MergeRefusalJSON{},
		Token: plan.Token,
	}
	for _, ticket := range plan.Tickets {
		response.Tickets = append(response.Tickets, MergeTicketJSON{ID: ticket.ID, Title: ticket.Title, Archived: ticket.Archived})
	}
	for _, workstream := range plan.Workstreams {
		response.Workstreams = append(response.Workstreams, MergeWorkstreamJSON{Slug: workstream.Slug, NewSlug: workstream.NewSlug, Title: workstream.Title})
	}
	for _, refusal := range plan.Refusals {
		response.Refusals = append(response.Refusals, MergeRefusalJSON{Reason: string(refusal.Reason), Message: refusal.Message})
	}
	return response
}

func (b boardAPI) mergePreview(w http.ResponseWriter, r *http.Request) {
	merge := b.projectMerge(w)
	if merge == nil {
		return
	}
	_, project := b.project(w, r)
	if project == nil {
		return
	}
	target := r.URL.Query().Get("target")
	if !mergeTarget(w, target) {
		return
	}
	plan, err := merge.PlanProjectMerge(project.Name, target, b.liveSessions)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mergePlanJSON(plan))
}

func (b boardAPI) mergeProject(w http.ResponseWriter, r *http.Request) {
	merge := b.projectMerge(w)
	if merge == nil {
		return
	}
	_, project := b.project(w, r)
	if project == nil {
		return
	}
	var request MergeRequest
	if !decode(w, r, &request) {
		return
	}
	if !mergeTarget(w, request.Target) {
		return
	}
	_, err := merge.MergeProject(project.Name, request.Target, request.Token, b.liveSessions, b.mergeHistory)
	var refused *store.MergeRefusedError
	switch {
	case errors.As(err, &refused):
		messages := make([]string, 0, len(refused.Refusals))
		for _, refusal := range refused.Refusals {
			messages = append(messages, refusal.Message)
		}
		writeError(w, http.StatusConflict, "merge_refused", "The merge cannot be made now: "+strings.Join(messages, "; "))
		return
	case err != nil:
		writeStoreError(w, err)
		return
	}
	b.saved(w, http.StatusOK, "", nil)
}
