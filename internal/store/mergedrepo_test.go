package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A merge lists the source's repositories in the target's project.yaml;
// the source's repository must then resolve to the target, not recreate
// the source (FH-210).
func TestProjectForFindsTheProjectAMergedRepositoryJoined(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	merge(t, s)
	for _, create := range []bool{true, false} {
		if name, err := s.ProjectFor("ccp", "/src/ccp", create); err != nil || name != "com" {
			t.Errorf("ProjectFor(ccp, create=%v) = %q, %v, want com", create, name, err)
		}
	}
	if name, err := s.FindProject("ccp", "/src/ccp"); err != nil || name != "com" {
		t.Errorf("FindProject(ccp) = %q, %v, want com", name, err)
	}
	if _, err := os.Stat(filepath.Join(root, "ccp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the merged project was recreated: %v", err)
	}
}

// A merged repository whose new project is archived waits for a restore
// like the project's own repositories (PRJ-5).
func TestProjectForAMergedRepositoryOfAnArchivedProject(t *testing.T) {
	t.Parallel()

	s, root := mergeStore(t)
	merge(t, s)
	if err := s.ArchiveProject("com"); err != nil {
		t.Fatal(err)
	}
	if name, err := s.ProjectFor("ccp", "/src/ccp", true); !errors.Is(err, ErrProjectArchived) || name != "com" {
		t.Errorf("ProjectFor(ccp) = %q, %v, want com archived", name, err)
	}
	if name, err := s.FindProject("ccp", "/src/ccp"); !errors.Is(err, ErrProjectArchived) || name != "com" {
		t.Errorf("FindProject(ccp) = %q, %v, want com archived", name, err)
	}
	if _, err := os.Stat(filepath.Join(root, "ccp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a project was created for an archived project's repository: %v", err)
	}
}

// Any project listing a repository owns it, whatever its name, also when
// the list was written by hand with a trailing slash; a repository no
// project lists still gets its own project (PRJ-5).
func TestProjectForUsesAnyProjectListingTheRepository(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, filepath.Join(root, "tools", "project.yaml"), "name: tools\nrepos:\n  - /src/cli/\n")
	write(t, filepath.Join(root, "cli", "project.yaml"), "name: cli\nrepos:\n  - /elsewhere/cli\n")
	s := open(t, root)
	// Copying linked files trusts the repository's names only (SEC-6).
	if name, err := s.NamedProject("cli", "/src/cli"); !errors.Is(err, ErrNotFound) || name != "cli-60a267" {
		t.Errorf("NamedProject(cli) = %q, %v, want the unlisted name cli-60a267", name, err)
	}
	if name, err := s.ProjectFor("cli", "/src/cli", true); err != nil || name != "tools" {
		t.Errorf("ProjectFor(cli) = %q, %v, want tools", name, err)
	}
	if name, err := s.ProjectFor("fresh", "/src/fresh", true); err != nil || name != "fresh" {
		t.Errorf("ProjectFor(fresh) = %q, %v, want a new project", name, err)
	}
	if _, err := os.Stat(filepath.Join(root, "fresh", "project.yaml")); err != nil {
		t.Errorf("unlisted repository did not create its project: %v", err)
	}
	if _, err := s.FindProject("other", "/src/other"); !errors.Is(err, ErrNotFound) {
		t.Errorf("FindProject(other) = %v, want ErrNotFound", err)
	}
}

// A ticket id that an entry written before a merge names in the merged
// project is found in the project that joined it, by the id's key; a live
// project is its own, and an id no live project numbers is not found
// (FH-211).
func TestTicketProjectFollowsAMergedProject(t *testing.T) {
	t.Parallel()

	s, _ := mergeStore(t)
	merge(t, s)
	for _, c := range []struct{ project, id, want string }{
		{"ccp", "CCP-1", "com"}, {"ccp", "OLD-7", "com"}, {"com", "CCP-1", "com"}, {"com", "COM-1", "com"},
	} {
		if got, err := s.TicketProject(c.project, c.id); err != nil || got != c.want {
			t.Errorf("TicketProject(%s, %s) = %q, %v, want %s", c.project, c.id, got, err, c.want)
		}
	}
	if got, err := s.TicketProject("ccp", "ZZ-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("TicketProject(ccp, ZZ-1) = %q, %v, want not found", got, err)
	}
	if _, err := s.TicketProject("../x", "CCP-1"); !errors.Is(err, ErrInvalidName) {
		t.Errorf("TicketProject(../x) = %v, want invalid name", err)
	}
}
