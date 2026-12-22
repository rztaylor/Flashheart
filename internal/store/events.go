package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Event log files and agent-created projects. The event log's format belongs
// to events; these primitives only confine, lock and name its files
// (<project>/.flashheart/events/YYYY-MM-DD.jsonl, STO-5).

var eventFileName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.jsonl$`)

func eventDir(project string) string { return path.Join(project, ".flashheart", "events") }

func (s *Store) checkEventFile(project, file string) error {
	if !eventFileName.MatchString(file) {
		return fmt.Errorf("event file %q: %w", file, ErrInvalidName)
	}
	return s.checkProject(project)
}

// AppendEventLines appends complete JSONL lines to a project's event file
// under the project lock, creating the file as needed.
func (s *Store) AppendEventLines(project, file string, lines []byte) error {
	if err := s.checkEventFile(project, file); err != nil {
		return err
	}
	release, err := s.lock(project)
	if err != nil {
		return err
	}
	defer release()
	return s.appendEventLinesLocked(project, file, lines)
}

// appendEventLinesLocked appends to an event file whose project lock the
// caller holds.
func (s *Store) appendEventLinesLocked(project, file string, lines []byte) error {
	root, _, err := s.handle()
	if err != nil {
		return err
	}
	if err := root.MkdirAll(eventDir(project), 0o755); err != nil {
		return fmt.Errorf("append events: %w", err)
	}
	name := path.Join(eventDir(project), file)
	handle, err := root.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("append events: %w", err)
	}
	_, writeErr := handle.Write(lines)
	return errors.Join(writeErr, handle.Close())
}

// EventFiles lists a project's event files in date order.
func (s *Store) EventFiles(project string) ([]string, error) {
	if err := s.checkProject(project); err != nil {
		return nil, err
	}
	entries, err := s.ReadDir(eventDir(project))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && eventFileName.MatchString(entry.Name()) {
			files = append(files, entry.Name())
		}
	}
	slices.Sort(files)
	return files, nil
}

// OpenEventFile opens a project's event file for reading.
func (s *Store) OpenEventFile(project, file string) (*os.File, error) {
	if err := s.checkEventFile(project, file); err != nil {
		return nil, err
	}
	root, _, err := s.handle()
	if err != nil {
		return nil, err
	}
	return root.Open(path.Join(eventDir(project), file))
}

// RemoveEventFile deletes one event file. Expiring old event files, with
// the session inboxes and hook activity state retention removes
// (PruneInboxes, PruneActivity), is the only deletion Flashheart performs
// unasked; the others are permanent deletes the user confirms
// (board-format.md, Event log).
func (s *Store) RemoveEventFile(project, file string) error {
	if err := s.checkEventFile(project, file); err != nil {
		return err
	}
	root, _, err := s.handle()
	if err != nil {
		return err
	}
	return root.Remove(path.Join(eventDir(project), file))
}

// IsProject reports whether name is an existing project.
func (s *Store) IsProject(name string) bool {
	_, fsys, err := s.handle()
	return err == nil && ValidProject(name) && isProject(fsys, name)
}

var unsafeProjectRun = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// ErrNoProject reports activity outside any git repository, which belongs to
// no project and is not recorded (PRJ-4).
var ErrNoProject = errors.New("not in a project: the working directory is not inside a git repository")

// ProjectName turns a repository directory name into a safe project name,
// or "" when nothing usable is left.
func ProjectName(name string) string {
	name = strings.Trim(unsafeProjectRun.ReplaceAllString(name, "-"), "-._")
	for strings.Contains(name, "..") {
		name = strings.ReplaceAll(name, "..", ".")
	}
	if len(name) > 200 {
		name = name[:200]
	}
	if name == "" || !safeName.MatchString(name) {
		return ""
	}
	return name
}

func repoSuffix(repo string) string {
	sum := sha256.Sum256([]byte(repo))
	return hex.EncodeToString(sum[:])[:6]
}

// ProjectFor returns the project for a repository's main checkout (PRJ-2):
// the project named after it, created with its name and repository but no
// key when create is set (PRJ-5, KEY-5). A project that records no
// repositories adopts this one; a project that records others leaves this
// repository to <name>-<6 hex of sha256(repo)> (PRJ-3). When neither name
// records the repository but another project does (a merge adds the
// source's repositories to the target, PRJ-7), that project is the answer
// and nothing is created. An empty repo means activity outside git, which
// has no project: ErrNoProject, and nothing is created (PRJ-4). A name
// with nothing usable becomes repo-<6 hex>. A repository whose project is
// archived gets that project's name with ErrProjectArchived, and nothing
// is created. Neither a project that already records the repository nor
// an archived one takes the root lock.
func (s *Store) ProjectFor(name, repo string, create bool) (string, error) {
	if repo == "" {
		return "", ErrNoProject
	}
	candidates := projectCandidates(name, repo)
	// Fast path without a lock: the project already records this
	// repository, under one of its names or (only when neither does)
	// another; an archived one only waits for a restore, so hooks there
	// never wait behind the root lock (NFR-4).
	if project, ok, err := s.recordingProject(candidates, repo, true); ok {
		return project, err
	}
	// An archived candidate that records no repositories waits too,
	// as projectForLocked would decide.
	for _, candidate := range candidates {
		if repos, live := s.projectRepos(candidate); live {
			if len(repos) == 0 {
				break
			}
			continue
		}
		if archived, ok := s.archivedRepos(candidate); ok {
			if len(archived) == 0 {
				return candidate, fmt.Errorf("project %q: %w", candidate, ErrProjectArchived)
			}
			continue
		}
		break
	}
	return s.projectForLocked(candidates, repo, create)
}

// FindProject is ProjectFor for callers that only read: it takes no lock and
// writes nothing, so a project that records no repositories is found but
// not given this one. A missing project is ErrNotFound with the name a
// write would create; outside git it is ErrNoProject.
func (s *Store) FindProject(name, repo string) (string, error) {
	return s.findProject(name, repo, true)
}

// NamedProject is FindProject without the scan for another project that
// lists the repository: only the names the repository maps to (PRJ-2,
// PRJ-3) count. Copying a linked file trusts nothing else, since a synced
// project.yaml can list any path (SEC-6).
func (s *Store) NamedProject(name, repo string) (string, error) {
	return s.findProject(name, repo, false)
}

func (s *Store) findProject(name, repo string, scan bool) (string, error) {
	if repo == "" {
		return "", ErrNoProject
	}
	candidates := projectCandidates(name, repo)
	if project, ok, err := s.recordingProject(candidates, repo, scan); ok {
		return project, err
	}
	for _, candidate := range candidates {
		repos, exists := s.projectRepos(candidate)
		switch {
		case exists && len(repos) == 0:
			return candidate, nil
		case exists:
			continue
		}
		if archived, ok := s.archivedRepos(candidate); ok {
			if len(archived) == 0 {
				return candidate, fmt.Errorf("project %q: %w", candidate, ErrProjectArchived)
			}
			continue
		}
		return candidate, fmt.Errorf("project %q: %w", candidate, ErrNotFound)
	}
	return "", fmt.Errorf("project for %s: %w", repo, ErrNotFound)
}

// recordingProject finds the project whose repos list repo: a live
// candidate, then an archived candidate (ErrProjectArchived), and only
// when neither does, any other live project and then any other archived
// one, unless scan is off. ok is false when no project lists it. The
// common case, a candidate that records the repository, reads one
// project.yaml as before; only a repository no candidate records pays for
// the scan.
func (s *Store) recordingProject(candidates []string, repo string, scan bool) (string, bool, error) {
	for _, candidate := range candidates {
		if repos, ok := s.projectRepos(candidate); ok && listsRepo(repos, repo) {
			return candidate, true, nil
		}
	}
	archived := func(project string) (string, bool, error) {
		return project, true, fmt.Errorf("project %q: %w", project, ErrProjectArchived)
	}
	for _, candidate := range candidates {
		if repos, ok := s.archivedRepos(candidate); ok && listsRepo(repos, repo) {
			return archived(candidate)
		}
	}
	if !scan {
		return "", false, nil
	}
	_, fsys, err := s.handle()
	if err != nil {
		return "", false, nil
	}
	live, _ := projects(fsys)
	for _, project := range live {
		if slices.Contains(candidates, project) {
			continue
		}
		if repos, _ := s.projectRepos(project); listsRepo(repos, repo) {
			return project, true, nil
		}
	}
	entries, _ := fs.ReadDir(fsys, archiveDir)
	for _, entry := range entries {
		if project := entry.Name(); !slices.Contains(candidates, project) {
			if repos, _ := s.archivedRepos(project); listsRepo(repos, repo) {
				return archived(project)
			}
		}
	}
	return "", false, nil
}

// listsRepo reports whether repos names repo, ignoring a trailing slash or
// other lexical differences a hand-edited list may have. Hooks record
// repositories with symbolic links resolved (gitinfo), so the paths compare
// as written.
func listsRepo(repos []string, repo string) bool {
	repo = filepath.Clean(repo)
	for _, listed := range repos {
		if filepath.Clean(listed) == repo {
			return true
		}
	}
	return false
}

// projectCandidates are the names a repository's project may have (PRJ-2,
// PRJ-3).
func projectCandidates(name, repo string) []string {
	base := ProjectName(name)
	if base == "" {
		base = "repo-" + repoSuffix(repo)
	}
	return []string{base, base + "-" + repoSuffix(repo)}
}

func (s *Store) projectForLocked(candidates []string, repo string, create bool) (string, error) {
	release, err := s.lock(".")
	if err != nil {
		return "", err
	}
	defer release()
	// Again under the lock: a merge may have listed the repository since.
	if project, ok, err := s.recordingProject(candidates, repo, true); ok {
		return project, err
	}
	for _, candidate := range candidates {
		repos, exists := s.projectRepos(candidate)
		switch {
		case exists && len(repos) == 0:
			return candidate, s.addRepo(candidate, repo)
		case exists:
			continue
		}
		// An archived project keeps its repositories: activity there waits
		// for a restore instead of starting an empty project (PRJ-5).
		if archived, ok := s.archivedRepos(candidate); ok {
			if len(archived) == 0 {
				return candidate, fmt.Errorf("project %q: %w", candidate, ErrProjectArchived)
			}
			continue
		}
		if !create {
			return "", fmt.Errorf("project %q: %w", candidate, ErrNotFound)
		}
		return candidate, s.createProject(candidate, repo)
	}
	return "", fmt.Errorf("project for %s: %w: both %s are taken by other repositories", repo, ErrInvalidInput, strings.Join(candidates, " and "))
}

// projectRepos reads a project's recorded repositories; ok is false when the
// project does not exist.
func (s *Store) projectRepos(project string) ([]string, bool) {
	if !s.IsProject(project) {
		return nil, false
	}
	data, err := s.ReadFile(path.Join(project, "project.yaml"))
	if err != nil {
		return nil, true
	}
	return parseProjectFile(project, data).Repos, true
}

func (s *Store) addRepo(project, repo string) error {
	release, err := s.lock(project)
	if err != nil {
		return err
	}
	defer release()
	name := path.Join(project, "project.yaml")
	data, err := s.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	out, err := addToProjectList(project, data, "repos", repo)
	if err != nil || string(out) == string(data) {
		return err
	}
	return s.WriteFileAtomic(name, out)
}

func (s *Store) createProject(project, repo string) error {
	if !ValidProject(project) {
		return fmt.Errorf("project %q: %w", project, ErrInvalidName)
	}
	content := "name: " + project + "\n"
	if repo != "" {
		quoted, err := yaml.Marshal([]string{repo})
		if err != nil {
			return err
		}
		content += "repos:\n" + indent(string(quoted))
	}
	return s.WriteFileAtomic(path.Join(project, "project.yaml"), []byte(content))
}

func indent(block string) string {
	lines := strings.SplitAfter(block, "\n")
	var b strings.Builder
	for _, line := range lines {
		if line != "" {
			b.WriteString("  " + line)
		}
	}
	return b.String()
}
