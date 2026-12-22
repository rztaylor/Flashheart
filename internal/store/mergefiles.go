package store

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/rztaylor/flashheart/internal/board"
	"github.com/rztaylor/flashheart/internal/mdfile"
)

// What a merge does with the rest of the source folder (FH-222, D95):
// its badge image becomes the target's when the target has none, and
// every other file the person put there is moved to
// <root>/.flashheart/merged/<source>/, so a merge deletes none of them.

// mergedDir holds the files kept from merged projects.
const mergedDir = ".flashheart/merged"

// finderFile is the macOS Finder's own file, neither listed nor kept.
const finderFile = ".DS_Store"

// mergeKept lists the entries of the source folder that no other step of
// the merge carries, relative to it: at its top, in its archive folder,
// and among its ticket folders and workstream files. image is the badge
// image the target takes, if any.
func (s *Store) mergeKept(source, image string) ([]string, error) {
	isTicket := func(entry fs.DirEntry) bool {
		_, _, ok := board.ParseFolder(entry.Name())
		return ok && entry.IsDir()
	}
	named := func(names ...string) func(fs.DirEntry) bool {
		return func(entry fs.DirEntry) bool { return slices.Contains(names, entry.Name()) }
	}
	var kept []string
	for _, folder := range []struct {
		dir     string
		carried func(fs.DirEntry) bool
	}{
		{".", func(entry fs.DirEntry) bool {
			return named("project.yaml", "tickets", "workstreams", archiveDir, ".flashheart")(entry) || image != "" && entry.Name() == image
		}},
		{"tickets", isTicket},
		{archiveDir, named("tickets")},
		{path.Join(archiveDir, "tickets"), isTicket},
		{"workstreams", isWorkstreamFile},
	} {
		entries, err := s.ReadDir(path.Join(source, folder.dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.Name() != finderFile && !folder.carried(entry) {
				kept = append(kept, path.Join(folder.dir, entry.Name()))
			}
		}
	}
	return kept, nil
}

// isWorkstreamFile reports whether an entry of a workstreams folder is a
// workstream's file.
func isWorkstreamFile(entry fs.DirEntry) bool {
	name := entry.Name()
	return strings.HasSuffix(name, ".md") && !strings.HasPrefix(name, ".") && !entry.IsDir() && ValidName(name)
}

// mergeKeptIn is the folder the source's kept files go to: a new one, with
// -2, -3 and so on when an earlier merge of a project of that name kept
// files.
func (s *Store) mergeKeptIn(source string) string {
	base := path.Join(mergedDir, source)
	name := base
	for n := 2; s.Exists(name); n++ {
		name = base + "-" + strconv.Itoa(n)
	}
	return name
}

// mergeFiles moves the source's badge image to the target, when the plan
// said so, and its kept files to the journal's KeptIn. It reads the folder
// again, so a file added since the plan is kept too.
func (s *Store) mergeFiles(journal *MergeJournal) error {
	source := journal.Source
	if !s.Exists(source) {
		return nil
	}
	if err := s.refuseLinks(source); err != nil {
		return err
	}
	if err := s.mergeImage(journal); err != nil {
		return err
	}
	kept, err := s.mergeKept(source, "")
	if err != nil || len(kept) == 0 {
		return err
	}
	if journal.KeptIn == "" {
		// Recorded before anything moves, so a resumed merge uses it too.
		journal.KeptIn = s.mergeKeptIn(source)
		if err := s.writeMergeJournal(journal); err != nil {
			return err
		}
	}
	if path.Dir(journal.KeptIn) != mergedDir || !ValidName(path.Base(journal.KeptIn)) {
		return fmt.Errorf("%w: files kept in %q", ErrInvalidName, journal.KeptIn)
	}
	for _, name := range kept {
		if err := s.Move(path.Join(source, name), path.Join(journal.KeptIn, name)); err != nil {
			return err
		}
		if err := s.mergeFaultAt("kept " + name); err != nil {
			return err
		}
	}
	return nil
}

// mergeImage moves the source's badge image into the target and names it
// in the target's project.yaml. An image the target was given since the
// plan stays; the source's is then kept with the other files.
func (s *Store) mergeImage(journal *MergeJournal) error {
	if journal.Image == "" {
		return nil
	}
	if !ValidName(journal.Image) {
		return fmt.Errorf("%w: image %q", ErrInvalidName, journal.Image)
	}
	from, to := path.Join(journal.Source, journal.Image), path.Join(journal.Target, journal.Image)
	name := path.Join(journal.Target, "project.yaml")
	data, err := s.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	current := parseProjectFile(journal.Target, data).Image
	if current != "" && s.Exists(path.Join(journal.Target, current)) {
		return nil
	}
	if s.Exists(from) {
		if s.Exists(to) {
			return nil
		}
		if err := s.Move(from, to); err != nil {
			return err
		}
		if err := s.mergeFaultAt("image"); err != nil {
			return err
		}
	}
	if !s.Exists(to) {
		return nil
	}
	out, err := mdfile.SetYAMLScalar(data, "image", journal.Image)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return s.WriteFileAtomic(name, out)
}
