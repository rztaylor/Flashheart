package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/rztaylor/flashheart/internal/board"
	"github.com/rztaylor/flashheart/internal/config"
)

// The merge (FH-205, D93; board-format §Merging projects). MergeProject
// takes the root lock and both projects' locks in name order, plans again
// and checks the token, writes a journal, then carries out its steps in
// order, recording each in the journal: a merge cut short anywhere is
// finished by ResumeMerge (run by serve at startup and by every merge
// call) and ends as one that was never interrupted. Every step is safe
// to run again.

// mergeJournalFile is the journal of the merge under way.
const mergeJournalFile = ".flashheart/merge.json"

// mergeJournalVersion is the journal format this build writes and reads.
const mergeJournalVersion = 1

// The merge's steps, in order (board-format §Merging projects). A later
// step can be added before mergeStepSource; a journal names the steps it
// has done, so one written by an older build runs the new step on resume
// (the history steps, FH-206, mergehistory.go, were added so).
const (
	mergeStepRenames     = "renames"
	mergeStepProject     = "project"
	mergeStepTickets     = "tickets"
	mergeStepWorkstreams = "workstreams"
	mergeStepPreferences = "preferences"
	mergeStepFiles       = "files"
	mergeStepSource      = "source"
)

var mergeSteps = []string{
	mergeStepRenames, mergeStepProject, mergeStepTickets, mergeStepWorkstreams, mergeStepPreferences,
	mergeStepEvents, mergeStepActivity, mergeStepInboxes, mergeStepRecord, mergeStepFiles, mergeStepSource,
}

// RefuseUnfinished: an earlier merge was cut short and is not finished
// yet (ResumeMerge), or its journal cannot be read.
const RefuseUnfinished MergeRefusalReason = "unfinished-merge"

// MergeJournal is <root>/.flashheart/merge.json, written before a merge
// changes anything and removed once it is done: what the merge does, from
// its plan, and the steps done so far.
type MergeJournal struct {
	Version    int               `json:"version"`
	Source     string            `json:"source"`
	Target     string            `json:"target"`
	SourceKey  string            `json:"sourceKey"`
	Started    string            `json:"started"`
	FormerKeys []string          `json:"formerKeys,omitempty"`
	Repos      []string          `json:"repos,omitempty"`
	Retired    []string          `json:"retired,omitempty"`
	Renames    map[string]string `json:"renames,omitempty"`
	// Image and KeptIn are the plan's (MergePlan).
	Image  string   `json:"image,omitempty"`
	KeptIn string   `json:"keptIn,omitempty"`
	Done   []string `json:"done"`
}

// MergeRefusedError is a merge its plan refuses; it matches
// ErrInvalidInput.
type MergeRefusedError struct {
	Refusals []MergeRefusal
}

func (e *MergeRefusedError) Error() string {
	messages := make([]string, 0, len(e.Refusals))
	for _, refusal := range e.Refusals {
		messages = append(messages, refusal.Message)
	}
	return "the merge cannot be made: " + strings.Join(messages, "; ")
}

// Unwrap lets errors.Is match ErrInvalidInput.
func (e *MergeRefusedError) Unwrap() error { return ErrInvalidInput }

// MergeProject merges live project source into live project target and
// returns the plan it carried out. It first finishes a merge left
// unfinished (ResumeMerge). token must be the Token of a plan made since
// nothing it covers changed, or the result is a *ConflictError; a plan
// with refusals is a *MergeRefusedError; either writes nothing. It plans
// again without a lock, so a stale token is refused at once, then again
// under the root lock and both projects' locks, asking live once more:
// live must not write to the board. A symbolic link on either project's
// path, its ticket folders' parents or a ticket folder of the source is
// refused (ErrInvalidInput) before anything is written. history carries
// the source's event log, activity state and inboxes (events.History).
func (s *Store) MergeProject(source, target, token string, live LiveSessions, history MergeHistory) (MergePlan, error) {
	if history == nil {
		return MergePlan{}, fmt.Errorf("merge %s into %s: %w: no history to carry its event log with", source, target, ErrInvalidInput)
	}
	if _, err := s.ResumeMerge(history); err != nil {
		return MergePlan{}, err
	}
	if _, err := s.checkMergePlan(source, target, token, live); err != nil {
		return MergePlan{}, err
	}
	releaseRoot, err := s.lock(".")
	if err != nil {
		return MergePlan{}, err
	}
	defer releaseRoot()
	names := []string{source, target}
	slices.Sort(names)
	for _, name := range names {
		release, err := s.lock(name)
		if err != nil {
			return MergePlan{}, err
		}
		defer release()
	}
	plan, err := s.checkMergePlan(source, target, token, live)
	if err != nil {
		return MergePlan{}, err
	}
	if err := s.refuseMergeLinks(source, target); err != nil {
		return MergePlan{}, err
	}
	journal := &MergeJournal{
		Version: mergeJournalVersion, Source: source, Target: target, SourceKey: plan.SourceKey,
		Started:    s.now().UTC().Format(time.RFC3339),
		FormerKeys: plan.FormerKeys, Repos: plan.Repos, Retired: plan.Retired, Renames: plan.Renames(),
		Image: plan.Image, KeptIn: plan.KeptIn, Done: []string{},
	}
	if err := s.writeMergeJournal(journal); err != nil {
		return MergePlan{}, err
	}
	if err := s.mergeFaultAt("journal"); err != nil {
		return MergePlan{}, err
	}
	return plan, s.runMerge(journal, history)
}

// checkMergePlan plans the merge and refuses it when the plan does or its
// token is not token.
func (s *Store) checkMergePlan(source, target, token string, live LiveSessions) (MergePlan, error) {
	plan, err := s.PlanProjectMerge(source, target, live)
	if err != nil {
		return MergePlan{}, err
	}
	if plan.Refused() {
		return MergePlan{}, &MergeRefusedError{Refusals: plan.Refusals}
	}
	if plan.Token != token {
		return MergePlan{}, &ConflictError{Name: "merge", Hash: plan.Token}
	}
	return plan, nil
}

// ResumeMerge finishes the merge an earlier call left unfinished, if its
// journal is there, under the root lock and the locks of its projects
// that still exist, and returns that journal; nil when there is none. A
// journal that cannot be read, or that a newer build wrote, is an error
// and is left for the person to look at. history is as MergeProject's.
func (s *Store) ResumeMerge(history MergeHistory) (*MergeJournal, error) {
	if !s.Exists(mergeJournalFile) {
		return nil, nil
	}
	if history == nil {
		return nil, fmt.Errorf("%s: %w: no history to carry the event log with", mergeJournalFile, ErrInvalidInput)
	}
	releaseRoot, err := s.lock(".")
	if err != nil {
		return nil, err
	}
	defer releaseRoot()
	journal, err := s.readMergeJournal()
	if err != nil || journal == nil {
		return nil, err
	}
	names := []string{journal.Source, journal.Target}
	slices.Sort(names)
	for _, name := range names {
		release, err := s.lock(name)
		if errors.Is(err, ErrNotFound) {
			// The source is removed in the last step.
			continue
		}
		if err != nil {
			return nil, err
		}
		defer release()
	}
	return journal, s.runMerge(journal, history)
}

// readMergeJournal reads the journal; nil when there is none.
func (s *Store) readMergeJournal() (*MergeJournal, error) {
	data, err := s.ReadFile(mergeJournalFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var journal MergeJournal
	if err := json.Unmarshal(data, &journal); err != nil {
		return nil, fmt.Errorf("%s: %w: it cannot be read (%v); finish or undo the merge by hand, then remove it", mergeJournalFile, ErrInvalidInput, err)
	}
	if journal.Version != mergeJournalVersion || !ValidProject(journal.Source) || !ValidProject(journal.Target) || journal.Source == journal.Target {
		return nil, fmt.Errorf("%s: %w: version %d of %q into %q is not a merge this version of Flashheart can finish", mergeJournalFile, ErrInvalidInput, journal.Version, journal.Source, journal.Target)
	}
	return &journal, nil
}

func (s *Store) writeMergeJournal(journal *MergeJournal) error {
	data, err := json.MarshalIndent(journal, "", "  ")
	if err != nil {
		return err
	}
	return s.WriteFileAtomic(mergeJournalFile, append(data, '\n'))
}

// unfinishedMerge describes a journal left by a merge, for a preview's
// refusal; "" when there is none.
func (s *Store) unfinishedMerge() string {
	if !s.Exists(mergeJournalFile) {
		return ""
	}
	journal, err := s.readMergeJournal()
	if err != nil {
		return err.Error()
	}
	if journal == nil {
		return ""
	}
	return fmt.Sprintf("the merge of %s into %s was cut short; it is finished when Flashheart next serves the board or merges a project", journal.Source, journal.Target)
}

// mergeFaultAt reports a test's injected failure at point.
func (s *Store) mergeFaultAt(point string) error {
	if s.mergeFault == nil {
		return nil
	}
	return s.mergeFault(point)
}

// runMerge carries out the journal's steps not done yet, recording each,
// then removes the journal. Callers hold the root lock and the projects'
// locks.
func (s *Store) runMerge(journal *MergeJournal, history MergeHistory) error {
	withHistory := func(step func(MergeHistory, *MergeJournal) error) func(*MergeJournal) error {
		return func(journal *MergeJournal) error { return step(history, journal) }
	}
	run := map[string]func(*MergeJournal) error{
		mergeStepRenames:     s.mergeRenames,
		mergeStepProject:     s.mergeProjectFile,
		mergeStepTickets:     s.mergeTickets,
		mergeStepWorkstreams: s.mergeWorkstreams,
		mergeStepPreferences: s.mergePreferences,
		mergeStepEvents:      withHistory(s.mergeEvents),
		mergeStepActivity:    withHistory(s.mergeActivity),
		mergeStepInboxes:     withHistory(s.mergeInboxes),
		mergeStepRecord:      withHistory(s.mergeRecord),
		mergeStepFiles:       s.mergeFiles,
		mergeStepSource:      s.mergeRemoveSource,
	}
	for _, step := range mergeSteps {
		if slices.Contains(journal.Done, step) {
			continue
		}
		if err := run[step](journal); err != nil {
			return fmt.Errorf("merge %s into %s, %s: %w", journal.Source, journal.Target, step, err)
		}
		if err := s.mergeFaultAt("step " + step); err != nil {
			return err
		}
		journal.Done = append(journal.Done, step)
		if err := s.writeMergeJournal(journal); err != nil {
			return err
		}
	}
	root, _, err := s.handle()
	if err != nil {
		return err
	}
	if err := root.Remove(mergeJournalFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// refuseMergeLinks refuses a symbolic link on either project's path, on
// its ticket folders' parents or workstreams folder, or as a source
// ticket folder or workstream file, so nothing is moved through one.
func (s *Store) refuseMergeLinks(source, target string) error {
	for _, project := range []string{source, target} {
		if err := s.refuseLinks(project); err != nil {
			return err
		}
		for _, dir := range append(slices.Clone(ticketDirs), "workstreams") {
			name := path.Join(project, dir)
			if !s.Exists(name) {
				continue
			}
			if err := s.refuseLinks(name); err != nil {
				return err
			}
		}
	}
	for _, dir := range append(slices.Clone(ticketDirs), "workstreams") {
		entries, err := s.ReadDir(path.Join(source, dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := s.refuseLinks(path.Join(source, dir, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeRenames renames each clashing workstream inside the source, with
// every reference to it there, before anything moves, so no target file
// is ever rewritten. A rename cut short inside its write left the new
// file and the old one: the old one is then removed and the references
// finished.
func (s *Store) mergeRenames(journal *MergeJournal) error {
	source := journal.Source
	if !s.IsDir(source) {
		return nil
	}
	froms := make([]string, 0, len(journal.Renames))
	for from := range journal.Renames {
		froms = append(froms, from)
	}
	slices.Sort(froms)
	for _, from := range froms {
		to := journal.Renames[from]
		if !board.ValidSlug(to) || !ValidName(from) {
			return fmt.Errorf("%w: rename %q to %q", ErrInvalidName, from, to)
		}
		dir := path.Join(source, "workstreams")
		oldName, newName := path.Join(dir, from+".md"), path.Join(dir, to+".md")
		t := s.begin()
		switch {
		case s.Exists(oldName) && !s.Exists(newName):
			if _, err := s.renameWorkstream(t, source, from, to); err != nil {
				return err
			}
		default:
			if s.Exists(oldName) {
				t.remove(oldName)
			}
			if _, err := s.renameWorkstreamReferences(t, source, from, to); err != nil {
				return err
			}
		}
		if err := t.commit(); err != nil {
			return err
		}
	}
	return nil
}

// mergeProjectFile adds the source's keys as former keys, its
// repositories and its retired ids to the target's project.yaml, keeping
// everything else, so the moved ids resolve to the target from the first
// ticket moved.
func (s *Store) mergeProjectFile(journal *MergeJournal) error {
	name := path.Join(journal.Target, "project.yaml")
	data, err := s.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	out := data
	for _, list := range []struct {
		field string
		items []string
	}{{"former_keys", journal.FormerKeys}, {"repos", journal.Repos}, {"retired", journal.Retired}} {
		for _, item := range list.items {
			if out, err = addToProjectList(journal.Target, out, list.field, item); err != nil {
				return err
			}
		}
	}
	if string(out) == string(data) {
		return nil
	}
	return s.WriteFileAtomic(name, out)
}

// mergeTickets moves the source's ticket folders, live and archived, into
// the same place in the target one by one, each a single rename inside
// the root, so a ticket is always in exactly one of them. A folder the
// target already has is refused.
func (s *Store) mergeTickets(journal *MergeJournal) error {
	for _, dir := range ticketDirs {
		entries, err := s.ReadDir(path.Join(journal.Source, dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if _, _, ok := board.ParseFolder(entry.Name()); !ok || !entry.IsDir() {
				continue
			}
			from := path.Join(journal.Source, dir, entry.Name())
			if err := s.refuseLinks(from); err != nil {
				return err
			}
			if err := s.Move(from, path.Join(journal.Target, dir, entry.Name())); err != nil {
				return err
			}
			if err := s.mergeFaultAt("ticket " + path.Join(dir, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeWorkstreams moves the source's workstream files into the target,
// renamed already; one the target already has is refused.
func (s *Store) mergeWorkstreams(journal *MergeJournal) error {
	entries, err := s.ReadDir(path.Join(journal.Source, "workstreams"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !isWorkstreamFile(entry) {
			continue
		}
		from := path.Join(journal.Source, "workstreams", name)
		if err := s.refuseLinks(from); err != nil {
			return err
		}
		if err := s.Move(from, path.Join(journal.Target, "workstreams", name)); err != nil {
			return err
		}
		if err := s.mergeFaultAt("workstream " + name); err != nil {
			return err
		}
	}
	return nil
}

// mergePreferences moves the source's UI preferences in config.yaml to
// the target (config.UI.MergeProject), best effort as a workstream
// rename's are (FH-170): a config.yaml that is missing, cannot be read
// as settings or cannot be written is left as it is. The caller holds
// the root lock.
func (s *Store) mergePreferences(journal *MergeJournal) error {
	data, err := s.readConfigFile()
	if err != nil || data == nil {
		return nil
	}
	settings, err := config.Parse(data)
	if err != nil {
		return nil
	}
	ui, changed := settings.UI.MergeProject(journal.Source, journal.Target, journal.Renames)
	if !changed {
		return nil
	}
	next, err := config.SetUI(data, ui)
	if err != nil {
		return nil
	}
	_ = s.WriteFileAtomic(ConfigFile, next)
	return nil
}

// mergeRemoveSource removes the source folder once no ticket folder or
// workstream file is left in it; the rest (its project.yaml and its
// .flashheart folder, whose history the steps before carried) goes with
// it. The source's key is not retired: the target owns it.
func (s *Store) mergeRemoveSource(journal *MergeJournal) error {
	source := journal.Source
	if !s.Exists(source) {
		return nil
	}
	if err := s.refuseLinks(source); err != nil {
		return err
	}
	for _, dir := range ticketDirs {
		files, err := s.ticketFiles(path.Join(source, dir))
		if err != nil {
			return err
		}
		if len(files) > 0 {
			return fmt.Errorf("%w: %s still holds tickets; it is not removed", ErrExists, source)
		}
	}
	if slugs, err := s.workstreamSlugs(source); err != nil || len(slugs) > 0 {
		return errors.Join(err, fmt.Errorf("%w: %s still holds workstreams; it is not removed", ErrExists, source))
	}
	root, _, err := s.handle()
	if err != nil {
		return err
	}
	return root.RemoveAll(source)
}
