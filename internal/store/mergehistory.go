package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// What a merge carries besides tickets (FH-206; board-format §Merging
// projects): the source's event log, its sessions' activity state and
// their inboxes, each a journal step before the source folder goes, and
// an event in the target recording the merge. The files' formats are not
// store's: a MergeHistory, which events provides, combines them. Every
// step writes a target file whole and atomically, then removes the source
// file, so a step run again after a crash combines the target's file
// with what is left of the source's; MergeHistory leaves out what the
// target holds already, so nothing is carried twice. Every writer of
// these files holds the project's lock, as the merge does both
// projects', so none appends while a step reads and replaces a file; one
// waiting for the source's lock finds it gone once the merge ends and
// writes nothing.

// MergeHistory combines a source's history files with a target's during
// a merge. Each method's result, combined with the same source again,
// must come back unchanged, so a step that crashed after writing it
// carries nothing twice when it runs again.
type MergeHistory interface {
	// MergeEvents returns a day's event file holding the target's events
	// and the source's not already in it, the source's recorded as
	// project to rather than from, in time order.
	MergeEvents(target, source []byte, from, to string) ([]byte, error)
	// MergeInbox returns a session's inbox holding the target's entries,
	// then the source's not already in it, those naming a ticket of
	// project from naming it in to.
	MergeInbox(target, source []byte, from, to string) ([]byte, error)
	// CombineActivity returns one session's hook activity state from its
	// state in both projects.
	CombineActivity(target, source []byte) ([]byte, error)
	// MergedEvent returns the event recording the merge the journal
	// describes, in the target's log: its day file and its line. The
	// same journal always gives the same line.
	MergedEvent(journal MergeJournal) (file string, line []byte, err error)
}

// The history steps, which run after preferences and before source.
const (
	mergeStepEvents   = "events"
	mergeStepActivity = "activity"
	mergeStepInboxes  = "inboxes"
	mergeStepRecord   = "record"
)

// historyDir is a project's folder of Flashheart's own files.
func historyDir(project string, dir ...string) string {
	return path.Join(append([]string{project, ".flashheart"}, dir...)...)
}

// historyFiles lists the regular files in the source's .flashheart/<dir>
// that keep returns true for, sorted; none when the folder is missing. A
// symbolic link on the folder's path is refused.
func (s *Store) historyFiles(project, dir string, keep func(name string) bool) ([]string, error) {
	folder := historyDir(project, dir)
	if !s.Exists(folder) {
		return nil, nil
	}
	if err := s.refuseLinks(folder); err != nil {
		return nil, err
	}
	entries, err := s.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type().IsRegular() && !strings.HasPrefix(name, ".") && ValidName(name) && keep(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// readHistoryFile reads a history file whole, nil when it is missing.
// Event files are not bounded as ticket files are: a busy day's log may
// pass a megabyte.
func (s *Store) readHistoryFile(name string) ([]byte, error) {
	root, _, err := s.handle()
	if err != nil {
		return nil, err
	}
	file, err := root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

// removeHistoryFile removes a source file once the target holds what it
// had.
func (s *Store) removeHistoryFile(name string) error {
	root, _, err := s.handle()
	if err != nil {
		return err
	}
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// carryHistoryFile writes combined into the target's file when it
// changes it, reports the point for tests, then removes the source's
// files.
func (s *Store) carryHistoryFile(target string, current, combined []byte, point string, sources ...string) error {
	if current == nil || !bytes.Equal(current, combined) {
		if err := s.WriteFileAtomic(target, combined); err != nil {
			return err
		}
	}
	if err := s.mergeFaultAt(point); err != nil {
		return err
	}
	for _, source := range sources {
		if err := s.removeHistoryFile(source); err != nil {
			return err
		}
	}
	return nil
}

// mergeEvents merges each of the source's event day files into the
// target's file of that day.
func (s *Store) mergeEvents(history MergeHistory, journal *MergeJournal) error {
	files, err := s.historyFiles(journal.Source, "events", eventFileName.MatchString)
	if err != nil {
		return err
	}
	for _, file := range files {
		from, to := path.Join(eventDir(journal.Source), file), path.Join(eventDir(journal.Target), file)
		source, err := s.readHistoryFile(from)
		if err != nil {
			return err
		}
		current, err := s.readHistoryFile(to)
		if err != nil {
			return err
		}
		combined, err := history.MergeEvents(current, source, journal.Source, journal.Target)
		if err != nil {
			return fmt.Errorf("%s: %w", from, err)
		}
		if err := s.carryHistoryFile(to, current, combined, "event "+file, from); err != nil {
			return err
		}
	}
	return nil
}

// mergeActivity moves each session's activity state to the target,
// combined with the session's state there when it has one.
func (s *Store) mergeActivity(history MergeHistory, journal *MergeJournal) error {
	files, err := s.historyFiles(journal.Source, "activity", func(name string) bool { return strings.HasSuffix(name, ".json") })
	if err != nil {
		return err
	}
	for _, file := range files {
		from, to := historyDir(journal.Source, "activity", file), historyDir(journal.Target, "activity", file)
		source, err := s.readHistoryFile(from)
		if err != nil {
			return err
		}
		current, err := s.readHistoryFile(to)
		if err != nil {
			return err
		}
		// A state moved whole before a crash is the target's now.
		combined := source
		if current != nil && !bytes.Equal(current, source) {
			if combined, err = history.CombineActivity(current, source); err != nil {
				return fmt.Errorf("%s: %w", from, err)
			}
		}
		if err := s.carryHistoryFile(to, current, combined, "activity "+file, from); err != nil {
			return err
		}
	}
	return nil
}

// mergeInboxes moves each session's inbox, in either location, after
// what waits for it in the target's inbox/; the source's old answers/
// file goes first, as a drain would put it.
func (s *Store) mergeInboxes(history MergeHistory, journal *MergeJournal) error {
	jsonl := func(name string) bool { return strings.HasSuffix(name, inboxExt) }
	names, err := s.historyFiles(journal.Source, inboxDir, jsonl)
	if err != nil {
		return err
	}
	legacy, err := s.historyFiles(journal.Source, legacyInboxDir, jsonl)
	if err != nil {
		return err
	}
	names = append(names, legacy...)
	slices.Sort(names)
	names = slices.Compact(names)
	for _, name := range names {
		old, from := historyDir(journal.Source, legacyInboxDir, name), historyDir(journal.Source, inboxDir, name)
		to := historyDir(journal.Target, inboxDir, name)
		var source []byte
		for _, file := range []string{old, from} {
			data, err := s.readHistoryFile(file)
			if err != nil {
				return err
			}
			source = joinLines(source, data)
		}
		current, err := s.readHistoryFile(to)
		if err != nil {
			return err
		}
		combined, err := history.MergeInbox(current, source, journal.Source, journal.Target)
		if err != nil {
			return fmt.Errorf("%s: %w", from, err)
		}
		if len(combined) == 0 && current == nil {
			// Nothing waits: no empty inbox is left in the target.
			if err := s.mergeFaultAt("inbox " + name); err != nil {
				return err
			}
			if err := errors.Join(s.removeHistoryFile(old), s.removeHistoryFile(from)); err != nil {
				return err
			}
			continue
		}
		if err := s.carryHistoryFile(to, current, combined, "inbox "+name, old, from); err != nil {
			return err
		}
	}
	return nil
}

// mergeRecord appends the event recording the merge to the target's log,
// unless a run cut short appended it already.
func (s *Store) mergeRecord(history MergeHistory, journal *MergeJournal) error {
	file, line, err := history.MergedEvent(*journal)
	if err != nil {
		return err
	}
	if !eventFileName.MatchString(file) || len(line) == 0 || bytes.Count(line, []byte("\n")) != 1 || line[len(line)-1] != '\n' {
		return fmt.Errorf("the merge's event %q in %q: %w", line, file, ErrInvalidInput)
	}
	current, err := s.readHistoryFile(path.Join(eventDir(journal.Target), file))
	if err != nil {
		return err
	}
	if bytes.HasPrefix(current, line) || bytes.Contains(current, append([]byte("\n"), line...)) {
		return nil
	}
	return s.appendEventLinesLocked(journal.Target, file, line)
}
