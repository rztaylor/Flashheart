package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/store"
)

// mergeBoard is a copy of the sample board in which beta (key BE, display
// name Beta) has ticket BE-1, a workstream whose slug alpha has too, a
// repository alpha does not list and a file Flashheart does not know.
func mergeBoard(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "board")
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "..", "testdata", "boards", "sample"))); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "beta", "project.yaml"), "key: BE\nnext_id: 2\nname: Beta\nrepos:\n  - /Users/example/src/beta\n")
	mustWrite(t, filepath.Join(root, "beta", "workstreams", "board-ui.md"), "---\nslug: board-ui\nstatus: active\npriority: low\ncreated: 2026-10-01\ntickets:\n  - BE-1\ndepends-on-workstreams: []\ntags: []\n---\n\n# Beta board\n\n## Goal\n\nShow beta.\n")
	mustWrite(t, filepath.Join(root, "beta", "notes.txt"), "scratch\n")
	return root
}

// snapshot fingerprints every file under root, so a test can say nothing
// changed.
func snapshot(t *testing.T, root string) string {
	t.Helper()
	hash := sha256.New()
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, name)
		hash.Write([]byte(relative + "\n"))
		if entry.Type().IsRegular() {
			data, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			hash.Write(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func merged(t *testing.T, root string) bool {
	t.Helper()
	_, betaErr := os.Stat(filepath.Join(root, "beta"))
	_, ticketErr := os.Stat(filepath.Join(root, "alpha", "tickets", "BE-1-hello"))
	return os.IsNotExist(betaErr) && ticketErr == nil
}

// The preview says what the board's dialog says: what moves, workstreams
// renamed, repositories added, the keys the target will own, the files
// kept and where, and that it cannot be undone.
func TestMergeDryRunShowsThePreviewAndChangesNothing(t *testing.T) {
	t.Parallel()

	root := mergeBoard(t)
	before := snapshot(t, root)
	h := newHarness(t)
	h.terminal, h.stdin = true, "y\n"
	code, stdout, stderr := h.run("merge", "beta", "alpha", "--dry-run", "--root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{
		"Merge Beta (beta) into Alpha (alpha)",
		"Merging moves 1 ticket and 1 workstream from Beta into Alpha",
		"Alpha will own the keys AL, BE, and new tickets get AL ids.",
		"Workstreams renamed:",
		"Beta board: board-ui becomes be-board-ui",
		"Repositories added:",
		"/Users/example/src/beta",
		"Files kept:",
		"These other files in Beta's folder move to .flashheart/merged/beta in the board folder.",
		"notes.txt",
		"a merge cannot be undone",
		"Nothing was changed (--dry-run). Run flashheart merge beta alpha to merge.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if snapshot(t, root) != before {
		t.Fatal("--dry-run changed the board")
	}
}

// The merge asks on a terminal and merges only on yes; --yes merges
// without asking; with no terminal and no --yes it refuses, exits 1 and
// changes nothing rather than waiting for an answer.
func TestMergeAsksBeforeMerging(t *testing.T) {
	t.Parallel()

	const prompt = "Merge Beta into Alpha? [y/N] "
	for _, test := range []struct {
		name     string
		terminal bool
		stdin    string
		args     []string
		code     int
		merged   bool
		asked    bool
		stdout   string
		stderr   string
	}{
		{name: "yes", terminal: true, stdin: "yes\n", merged: true, asked: true, stdout: "Merged Beta into Alpha: 1 ticket and 1 workstream moved; Alpha owns the keys AL, BE."},
		{name: "no", terminal: true, stdin: "n\n", asked: true, stdout: "Nothing was changed."},
		{name: "end of input", terminal: true, asked: true, stdout: "Nothing was changed."},
		{name: "--yes", args: []string{"--yes"}, merged: true, stdout: "Merged Beta into Alpha"},
		{name: "--yes in a terminal", terminal: true, args: []string{"--yes"}, merged: true, stdout: "Merged Beta into Alpha"},
		{name: "no terminal", stdin: "y\n", code: 1, stderr: "flashheart: nothing was merged: merge asks before it merges, and there is no terminal to ask in; run flashheart merge beta alpha --yes to merge\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			root := mergeBoard(t)
			h := newHarness(t)
			h.terminal, h.stdin = test.terminal, test.stdin
			code, stdout, stderr := h.run(append([]string{"merge", "beta", "alpha", "--root", root}, test.args...)...)
			if code != test.code {
				t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if !strings.Contains(stdout, "Merging moves 1 ticket") {
				t.Errorf("no preview:\n%s", stdout)
			}
			if asked := strings.Contains(stderr, prompt); asked != test.asked {
				t.Errorf("asked = %v, stderr %q", asked, stderr)
			}
			if !strings.Contains(stdout, test.stdout) {
				t.Errorf("stdout lacks %q:\n%s", test.stdout, stdout)
			}
			if test.stderr != "" && stderr != test.stderr {
				t.Errorf("stderr = %q, want %q", stderr, test.stderr)
			}
			if got := merged(t, root); got != test.merged {
				t.Fatalf("merged = %v", got)
			}
		})
	}
}

// A merge from the command line is recorded in the target's log by the
// person, as one from the board is.
func TestMergeRecordsTheMergeInTheTargetsLog(t *testing.T) {
	t.Parallel()

	root := mergeBoard(t)
	if code, _, stderr := newHarness(t).run("merge", "beta", "alpha", "--yes", "--root", root); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	files := store.New(root)
	t.Cleanup(func() { files.Close() })
	recorded := false
	if err := events.New(files).Read("alpha", time.Time{}, func(e events.Event) {
		recorded = recorded || (e.Kind == events.ProjectMerged && e.Run == events.Human)
	}); err != nil {
		t.Fatal(err)
	}
	if !recorded {
		t.Error("alpha's log does not record the merge")
	}
}

// A refused merge prints its reasons to stderr, nothing to stdout, exits
// 1 and changes nothing, dry run or not.
func TestMergeRefusalPrintsItsReasonAndExitsOne(t *testing.T) {
	t.Parallel()

	live := func(t *testing.T, root string) {
		files := store.New(root)
		defer files.Close()
		if err := events.New(files).Append(events.Event{Time: time.Now(), Run: "claude:busy", Agent: "claude", Kind: events.RunStart, Project: "beta", Data: events.RunStartData{Kind: events.KindSession}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name           string
		prepare        func(*testing.T, string)
		source, target string
		says           string
	}{
		{name: "live session", prepare: live, source: "beta", target: "alpha", says: "flashheart: Beta cannot be merged into Alpha: "},
		{name: "same project", source: "beta", target: "BE", says: "flashheart: beta cannot be merged into beta: a project cannot be merged into itself"},
		{name: "missing", source: "nope", target: "alpha", says: "flashheart: nope cannot be merged into alpha: there is no project called nope"},
	} {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s dry run %v", test.name, dryRun), func(t *testing.T) {
				t.Parallel()

				root := mergeBoard(t)
				if test.prepare != nil {
					test.prepare(t, root)
				}
				before := snapshot(t, root)
				args := []string{"merge", test.source, test.target, "--yes", "--root", root}
				if dryRun {
					args = []string{"merge", test.source, test.target, "--dry-run", "--root", root}
				}
				code, stdout, stderr := newHarness(t).run(args...)
				if code != 1 || stdout != "" {
					t.Fatalf("code %d, stdout %q", code, stdout)
				}
				if !strings.HasPrefix(stderr, test.says) || strings.Count(stderr, "\n") != 1 {
					t.Fatalf("stderr = %q, want %q…", stderr, test.says)
				}
				if snapshot(t, root) != before {
					t.Fatal("a refused merge changed the board")
				}
			})
		}
	}
}

// Projects are named by folder name, key or former key, keys in any case.
func TestMergeNamesProjectsByNameOrKey(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name           string
		formerKeys     string
		source, target string
	}{
		{name: "names", source: "beta", target: "alpha"},
		{name: "keys", source: "BE", target: "AL"},
		{name: "keys in lower case", source: "be", target: "al"},
		{name: "former key", formerKeys: "former_keys: [OLD]\n", source: "beta", target: "old"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			root := mergeBoard(t)
			if test.formerKeys != "" {
				mustWrite(t, filepath.Join(root, "alpha", "project.yaml"), "key: AL\n"+test.formerKeys+"next_id: 9\nname: Alpha\nrepos:\n  - /Users/example/src/alpha\n")
			}
			code, stdout, stderr := newHarness(t).run("merge", test.source, test.target, "--yes", "--root", root)
			if code != 0 {
				t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if !merged(t, root) {
				t.Fatalf("not merged:\n%s", stdout)
			}
		})
	}
}

// A board changed between the preview and the answer is not merged: the
// person is told to look at the preview again.
func TestMergeRefusesWhenTheBoardChangedSinceThePreview(t *testing.T) {
	t.Parallel()

	root := mergeBoard(t)
	h := newHarness(t)
	h.terminal = true
	deps := h.deps()
	deps.Stdin = readerFunc(func(p []byte) (int, error) {
		mustWrite(t, filepath.Join(root, "beta", "tickets", "BE-1-hello", "BE-1-hello.md"), "---\nid: BE-1\nstatus: backlog\ntype: feature\npriority: low\ncreated: 2026-10-01\n---\n# Hello, changed\n")
		return copy(p, "y\n"), nil
	})
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"merge", "beta", "alpha", "--root", root}, &stdout, &stderr, deps)
	if code != 1 {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
	if want := "flashheart: nothing was merged: the board changed since the preview; run flashheart merge beta alpha again to see it\n"; stderr.String() != "\nMerge Beta into Alpha? [y/N] "+want {
		t.Errorf("stderr = %q", stderr.String())
	}
	if merged(t, root) {
		t.Fatal("merged a changed board")
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestMergeUsage(t *testing.T) {
	t.Parallel()

	root := mergeBoard(t)
	for _, args := range [][]string{
		{"merge"},
		{"merge", "beta"},
		{"merge", "beta", "alpha", "gamma"},
		{"merge", "beta", "alpha", "--yes", "--dry-run"},
	} {
		code, stdout, stderr := newHarness(t).run(append(args, "--root", root)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "Usage: flashheart") {
			t.Errorf("%v: code %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	code, _, stderr := newHarness(t).run("merge", "beta", "alpha", "--root", filepath.Join(root, "missing"))
	if code != 1 || !strings.Contains(stderr, "does not exist") {
		t.Errorf("missing root: code %d, stderr %q", code, stderr)
	}
}
