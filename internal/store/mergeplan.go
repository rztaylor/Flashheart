package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/rztaylor/flashheart/internal/board"
)

// Merging one project into another (FH-204, FH-205, D92): the source's
// tickets, live and archived, and its workstreams join the target with
// their ids, and the target takes on the source's keys as former keys
// (FH-203). PlanProjectMerge is the preview the board and the command line
// show before the merge, and its Token is what the merge must be given.

// MergeRefusalReason says why a merge cannot be made, for callers that
// word or map it themselves.
type MergeRefusalReason string

const (
	// RefuseSameProject: the source is the target.
	RefuseSameProject MergeRefusalReason = "same-project"
	// RefuseMissing: there is no live or archived project of that name.
	RefuseMissing MergeRefusalReason = "missing"
	// RefuseArchived: the project is archived; restore it first.
	RefuseArchived MergeRefusalReason = "archived"
	// RefuseNoKey: the target has no key of its own in project.yaml.
	RefuseNoKey MergeRefusalReason = "no-key"
	// RefuseLiveSession: a live agent session works in the source or
	// holds a claim on one of its tickets.
	RefuseLiveSession MergeRefusalReason = "live-session"
	// RefuseDuplicateID: an id would be in the target twice afterwards,
	// counting archived and retired ids.
	RefuseDuplicateID MergeRefusalReason = "duplicate-id"
)

// MergeRefusal is one reason a merge cannot be made, with a message for
// the person.
type MergeRefusal struct {
	Reason  MergeRefusalReason
	Message string
}

// LiveSession is an agent session the caller knows is live (not ended):
// its run, its home project and the ticket it holds a live claim on, if
// any. Store does not read the event log; the caller folds it (runs).
type LiveSession struct {
	Run, Project, Claim string
}

// LiveSessions reports the live sessions now. A nil LiveSessions knows of
// none.
type LiveSessions func() ([]LiveSession, error)

// MergeTicket is a source ticket the merge moves.
type MergeTicket struct {
	ID, Title string
	// Folder is the ticket folder's name, kept by the move.
	Folder   string
	Archived bool
}

// MergeWorkstream is a source workstream the merge moves. NewSlug is its
// slug in the target: Slug, unless the target has a workstream of that
// slug, when it is the source key's prefixed form (mergeSlug).
type MergeWorkstream struct {
	Slug, NewSlug, Title string
}

// MergePlan is what merging Source into Target would do. Refusals list
// why it cannot be made; Token is set only when there are none, and
// fingerprints everything the plan read (mergeToken).
type MergePlan struct {
	Source, Target                       string
	SourceDisplayName, TargetDisplayName string
	SourceKey, TargetKey                 string
	// Tickets are the source's live tickets, then its archived ones, each
	// in id order.
	Tickets []MergeTicket
	// Workstreams are the source's, in slug order.
	Workstreams []MergeWorkstream
	// Repos are the source's repositories the target does not list yet.
	Repos []string
	// Retired are the source's retired ids, carried so none is reused.
	Retired []string
	// FormerKeys are the keys the target gains: the source's key (unless
	// derived and unused) and its own former keys. Keys are every key the
	// target owns afterwards, its key first.
	FormerKeys, Keys []string
	// Left are entries of the source folder the merge does not carry and
	// that go with it: files Flashheart does not know, relative to it.
	Left []string
	// Warnings are things to know that do not stop the merge, such as
	// workstream titles both projects use.
	Warnings []string
	Refusals []MergeRefusal
	Token    string
}

// Refused reports whether the plan cannot be carried out.
func (p MergePlan) Refused() bool { return len(p.Refusals) > 0 }

// LiveTickets counts the live tickets that move.
func (p MergePlan) LiveTickets() int {
	return len(p.Tickets) - p.ArchivedTickets()
}

// ArchivedTickets counts the archived tickets that move.
func (p MergePlan) ArchivedTickets() int {
	count := 0
	for _, ticket := range p.Tickets {
		if ticket.Archived {
			count++
		}
	}
	return count
}

// Renames maps each renamed workstream's source slug to its new one.
func (p MergePlan) Renames() map[string]string {
	renames := map[string]string{}
	for _, workstream := range p.Workstreams {
		if workstream.NewSlug != workstream.Slug {
			renames[workstream.Slug] = workstream.NewSlug
		}
	}
	return renames
}

func (p *MergePlan) refuse(reason MergeRefusalReason, format string, args ...any) {
	p.Refusals = append(p.Refusals, MergeRefusal{Reason: reason, Message: fmt.Sprintf(format, args...)})
}

// PlanProjectMerge previews merging live project source into live project
// target. It takes no lock and writes nothing; the merge plans again
// under its locks and goes ahead only when that plan's token is the one
// it was given. A name that is not a project name is ErrInvalidName; every
// other reason not to merge is a refusal in the plan. live, when not nil,
// is asked once for the live sessions; its error is returned.
func (s *Store) PlanProjectMerge(source, target string, live LiveSessions) (MergePlan, error) {
	for _, name := range []string{source, target} {
		if !ValidProject(name) {
			return MergePlan{}, fmt.Errorf("project %q: %w", name, ErrInvalidName)
		}
	}
	plan := MergePlan{Source: source, Target: target}
	if source == target {
		plan.refuse(RefuseSameProject, "a project cannot be merged into itself; choose another target")
		return plan, nil
	}
	if unfinished := s.unfinishedMerge(); unfinished != "" {
		plan.refuse(RefuseUnfinished, "%s", unfinished)
	}
	_, fsys, err := s.handle()
	if err != nil {
		return MergePlan{}, err
	}
	for _, name := range []string{source, target} {
		switch {
		case isProject(fsys, name):
		case isProject(fsys, path.Join(archiveDir, name)):
			plan.refuse(RefuseArchived, "project %s is archived; restore it first", name)
		default:
			plan.refuse(RefuseMissing, "there is no project called %s", name)
		}
	}
	if plan.Refused() {
		return plan, nil
	}
	from, err := s.ReadProject(source)
	if err != nil {
		return MergePlan{}, err
	}
	into, err := s.ReadProject(target)
	if err != nil {
		return MergePlan{}, err
	}
	archived, err := s.ReadArchived(source)
	if err != nil {
		return MergePlan{}, err
	}
	plan.SourceDisplayName, plan.TargetDisplayName = from.DisplayName, into.DisplayName
	plan.SourceKey, plan.TargetKey = from.Key, into.Key
	if into.KeyDerived {
		plan.refuse(RefuseNoKey, "project %s has no key of its own yet; choose one for it before merging into it", target)
	}

	tickets := slices.Clone(from.Tickets)
	slices.SortStableFunc(tickets, func(a, b board.Ticket) int { return board.CompareIDs(a.ID, b.ID) })
	for _, ticket := range tickets {
		plan.Tickets = append(plan.Tickets, MergeTicket{ID: ticket.ID, Title: ticket.Title, Folder: ticket.Folder})
	}
	for _, item := range archived {
		plan.Tickets = append(plan.Tickets, MergeTicket{ID: item.Ticket.ID, Title: item.Ticket.Title, Folder: item.Ticket.Folder, Archived: true})
	}
	plan.refuseDuplicates(from, into)
	if err := plan.refuseLive(live); err != nil {
		return MergePlan{}, err
	}
	if err := s.planWorkstreams(&plan, from, into); err != nil {
		return MergePlan{}, err
	}
	for _, repo := range from.Repos {
		if !slices.Contains(into.Repos, repo) && !slices.Contains(plan.Repos, repo) {
			plan.Repos = append(plan.Repos, repo)
		}
	}
	plan.Retired = slices.Clone(from.Retired)
	var keys []string
	if !from.KeyDerived || from.OwnsIDs() {
		keys = append(keys, from.Key)
	}
	for _, key := range append(keys, from.FormerKeys...) {
		if key != "" && !into.HasKey(key) && !slices.Contains(plan.FormerKeys, key) {
			plan.FormerKeys = append(plan.FormerKeys, key)
		}
	}
	plan.Keys = append(into.Keys(), plan.FormerKeys...)
	if plan.Left, err = s.mergeLeftovers(source); err != nil {
		return MergePlan{}, err
	}
	if plan.Refused() {
		return plan, nil
	}
	if plan.Token, err = s.mergeToken(source, target); err != nil {
		return MergePlan{}, err
	}
	return plan, nil
}

// refuseDuplicates refuses ids, live, archived or retired, that both
// projects have.
func (p *MergePlan) refuseDuplicates(from, into board.Project) {
	owned := func(project board.Project) []string {
		return slices.Concat(ticketIDs(project.Tickets), project.Archived, project.Retired)
	}
	targetIDs := owned(into)
	var duplicates []string
	for _, id := range owned(from) {
		if slices.Contains(targetIDs, id) && !slices.Contains(duplicates, id) {
			duplicates = append(duplicates, id)
		}
	}
	if len(duplicates) > 0 {
		slices.SortFunc(duplicates, board.CompareIDs)
		p.refuse(RefuseDuplicateID, "%s would be in %s twice (live, archived or deleted in both projects); delete or rename one first", strings.Join(duplicates, ", "), into.Name)
	}
}

// refuseLive refuses live sessions working in the source or holding a
// claim on one of its tickets.
func (p *MergePlan) refuseLive(live LiveSessions) error {
	if live == nil {
		return nil
	}
	sessions, err := live()
	if err != nil {
		return err
	}
	for _, session := range sessions {
		switch {
		case session.Project == p.Source:
			p.refuse(RefuseLiveSession, "session %s is working in %s; let it finish or end it first", session.Run, p.Source)
		case session.Claim != "" && slices.ContainsFunc(p.Tickets, func(ticket MergeTicket) bool { return ticket.ID == session.Claim }):
			p.refuse(RefuseLiveSession, "session %s holds a claim on %s; let it finish or release it first", session.Run, session.Claim)
		}
	}
	return nil
}

// planWorkstreams lists the source's workstreams with their slugs in the
// target, and warns of titles both projects use.
func (s *Store) planWorkstreams(plan *MergePlan, from, into board.Project) error {
	sourceSlugs, err := s.workstreamSlugs(from.Name)
	if err != nil {
		return err
	}
	targetSlugs, err := s.workstreamSlugs(into.Name)
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, slug := range slices.Concat(sourceSlugs, targetSlugs) {
		taken[slug] = true
	}
	titles := func(project board.Project) map[string]string {
		out := map[string]string{}
		for _, workstream := range project.Workstreams {
			out[workstream.Slug] = workstream.Title
		}
		return out
	}
	sourceTitles, targetTitles := titles(from), titles(into)
	for _, slug := range sourceSlugs {
		workstream := MergeWorkstream{Slug: slug, NewSlug: slug, Title: sourceTitles[slug]}
		if workstream.Title == "" {
			workstream.Title = slug
		}
		if slices.Contains(targetSlugs, slug) {
			workstream.NewSlug = mergeSlug(from.Key, slug, func(candidate string) bool { return taken[candidate] })
			taken[workstream.NewSlug] = true
		}
		plan.Workstreams = append(plan.Workstreams, workstream)
		for _, other := range targetSlugs {
			if board.SameWorkstreamTitle(workstream.Title, targetTitles[other]) {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("workstream %q is in both projects (%s in %s, %s in %s); retitle one afterwards to tell them apart", workstream.Title, slug, from.Name, other, into.Name))
			}
		}
	}
	return nil
}

// maxSlug is the longest workstream slug (board.ValidSlug).
const maxSlug = 100

// mergeSlug is the slug a source workstream takes when the target has its
// slug: <key in lower case>-<slug>, or, when taken says that is used too,
// that with -2, -3 and so on, skipping numbers that end in 0. It is
// shortened to stay a valid slug.
func mergeSlug(key, slug string, taken func(string) bool) string {
	base := strings.ToLower(key) + "-" + slug
	if len(base) > maxSlug {
		base = base[:maxSlug]
	}
	if !taken(base) {
		return base
	}
	for n := 2; ; n++ {
		if n%10 == 0 {
			continue
		}
		suffix := "-" + strconv.Itoa(n)
		candidate := base
		if len(candidate)+len(suffix) > maxSlug {
			candidate = candidate[:maxSlug-len(suffix)]
		}
		if candidate += suffix; !taken(candidate) {
			return candidate
		}
	}
}

// mergeCarried are the entries of a project folder the merge carries or
// replaces; anything else is left to go with the folder.
var mergeCarried = []string{"project.yaml", "tickets", "workstreams", archiveDir, ".flashheart"}

// mergeLeftovers lists what the merge would not carry out of the source
// folder: entries it does not know at the top, and entries of its ticket
// folders' parents that are not ticket folders.
func (s *Store) mergeLeftovers(source string) ([]string, error) {
	_, fsys, err := s.handle()
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(fsys, source)
	if err != nil {
		return nil, err
	}
	var left []string
	for _, entry := range entries {
		if !slices.Contains(mergeCarried, entry.Name()) {
			left = append(left, entry.Name())
		}
	}
	for _, dir := range ticketDirs {
		entries, _ := fs.ReadDir(fsys, path.Join(source, dir))
		for _, entry := range entries {
			if _, _, ok := board.ParseFolder(entry.Name()); !ok || !entry.IsDir() {
				left = append(left, path.Join(dir, entry.Name()))
			}
		}
	}
	return left, nil
}

// mergeToken fingerprints what a merge of source into target depends on:
// every file of the source but its own .flashheart folder (event log,
// inboxes, locks), by path, size and, for markdown and YAML, content; and
// of the target, project.yaml, its ticket folders' names and its
// workstream files. Agents' work elsewhere in the target leaves it alone,
// so a preview does not go stale while the target is in use.
func (s *Store) mergeToken(source, target string) (string, error) {
	_, fsys, err := s.handle()
	if err != nil {
		return "", err
	}
	token := sha256.New()
	fmt.Fprintf(token, "merge %s into %s\n", source, target)
	private := path.Join(source, ".flashheart")
	err = fs.WalkDir(fsys, source, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == private {
			return fs.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		fingerprintFile(token, fsys, name, entry)
		return nil
	})
	if err != nil {
		return "", err
	}
	if data, err := fs.ReadFile(fsys, path.Join(target, "project.yaml")); err == nil {
		fmt.Fprintf(token, "target project.yaml %s\n", Hash(data))
	}
	for _, dir := range ticketDirs {
		entries, _ := fs.ReadDir(fsys, path.Join(target, dir))
		for _, entry := range entries {
			fmt.Fprintf(token, "target %s/%s\n", dir, entry.Name())
		}
	}
	entries, _ := fs.ReadDir(fsys, path.Join(target, "workstreams"))
	for _, entry := range entries {
		fingerprintFile(token, fsys, path.Join(target, "workstreams", entry.Name()), entry)
	}
	return hex.EncodeToString(token.Sum(nil)), nil
}

// fingerprintFile writes a file's path, size and modification time, and
// for markdown and YAML its content's hash, to token.
func fingerprintFile(token hash.Hash, fsys fs.FS, name string, entry fs.DirEntry) {
	info, err := entry.Info()
	if err != nil {
		fmt.Fprintf(token, "file %s ?\n", name)
		return
	}
	fmt.Fprintf(token, "file %s %d %d", name, info.Size(), info.ModTime().UnixNano())
	if ext := path.Ext(name); !entry.IsDir() && (ext == ".md" || ext == ".yaml") {
		if data, err := fs.ReadFile(fsys, name); err == nil {
			fmt.Fprintf(token, " %s", Hash(data))
		}
	}
	fmt.Fprintln(token)
}
