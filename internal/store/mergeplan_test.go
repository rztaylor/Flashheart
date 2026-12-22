package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// mergeTicket is a ticket file with id, status and optional extra
// frontmatter lines.
func mergeTicket(id, title, extra string) string {
	return "---\nid: " + id + "\nstatus: backlog\ntype: feature\npriority: low\ncreated: 2026-10-01\n" + extra + "---\n\n# " + title + "\n"
}

func mergeWorkstream(slug, title, extra string) string {
	return "---\nslug: " + slug + "\nstatus: active\n" + extra + "---\n\n# " + title + "\n"
}

// mergeRoot is a board with target com (COM) and source ccp (CCP, formerly
// OLD): live and archived tickets, a retired id, a files index, review and
// activity, workstreams one of which (ui) clashes with com's, repositories,
// UI preferences, and a third project ops whose ticket depends on CCP-1.
func mergeRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put := func(name, content string) { write(t, filepath.Join(root, filepath.FromSlash(name)), content) }
	put("com/project.yaml", "key: COM\nnext_id: 3\nname: Commerce\nrepos:\n  - /src/com\n  - /src/shared\nimage: image.png\n")
	put("com/image.png", "\x89PNG\r\n\x1a\n0000")
	put("com/tickets/COM-1-checkout/COM-1-checkout.md", mergeTicket("COM-1", "Checkout", "workstream: ui\n"))
	put("com/.archive/tickets/COM-2-old/COM-2-old.md", mergeTicket("COM-2", "Old", ""))
	put("com/workstreams/ui.md", mergeWorkstream("ui", "Commerce UI", "tickets: [COM-1]\n"))
	put("com/workstreams/billing.md", mergeWorkstream("billing", "Billing", ""))

	put("ccp/project.yaml", "key: CCP\nformer_keys: [OLD]\nnext_id: 4\nretired: [CCP-3]\nname: Control panel\nrepos:\n  - /src/ccp\n  - /src/shared\n")
	put("ccp/tickets/CCP-1-panel/CCP-1-panel.md", mergeTicket("CCP-1", "Panel", "workstream: ui\ndepends-on-workstreams: [api]\n"))
	put("ccp/tickets/CCP-1-panel/review.md", "# Review: Panel\n")
	put("ccp/tickets/CCP-1-panel/activity.md", "# Activity\n")
	put("ccp/tickets/CCP-1-panel/files/index.yaml", "- file: 20261003T1000-shot.png\n  caption: Shot\n  kind: screenshot\n  added: 2026-10-03T10:00:00Z\n")
	put("ccp/tickets/CCP-1-panel/files/20261003T1000-shot.png", "\x89PNG\r\n\x1a\n0000")
	put("ccp/tickets/OLD-9-legacy/OLD-9-legacy.md", mergeTicket("OLD-9", "Legacy", "workstream: api\n"))
	put("ccp/.archive/tickets/CCP-2-gone/CCP-2-gone.md", mergeTicket("CCP-2", "Gone", "workstream: ui\n"))
	put("ccp/workstreams/ui.md", mergeWorkstream("ui", "Panel UI", "tickets: [CCP-1, CCP-2]\ndepends-on-workstreams: [api]\n"))
	put("ccp/workstreams/api.md", mergeWorkstream("api", "API", "tickets: [OLD-9]\n"))
	put("ccp/.flashheart/events/2026-10-05.jsonl", "{}\n")

	put("ops/project.yaml", "key: OPS\nnext_id: 2\n")
	put("ops/tickets/OPS-1-deploy/OPS-1-deploy.md", mergeTicket("OPS-1", "Deploy", "depends-on: [CCP-1]\n"))
	return root
}

// rootFiles reads every file under root but lock files, by slash path.
func rootFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() == "lock" || entry.Type()&fs.ModeSymlink != 0 {
			return err
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, name)
		files[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func refusalReasons(plan MergePlan) []MergeRefusalReason {
	var out []MergeRefusalReason
	for _, refusal := range plan.Refusals {
		out = append(out, refusal.Reason)
	}
	return out
}

func TestPlanProjectMergeListsWhatMoves(t *testing.T) {
	t.Parallel()

	root := mergeRoot(t)
	s := open(t, root)
	before := rootFiles(t, root)
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Refusals) != 0 || plan.Token == "" {
		t.Fatalf("refusals = %+v token = %q", plan.Refusals, plan.Token)
	}
	if plan.Source != "ccp" || plan.Target != "com" || plan.SourceKey != "CCP" || plan.TargetKey != "COM" ||
		plan.SourceDisplayName != "Control panel" || plan.TargetDisplayName != "Commerce" {
		t.Errorf("projects = %+v", plan)
	}
	var tickets []string
	for _, ticket := range plan.Tickets {
		label := ticket.ID + " " + ticket.Title
		if ticket.Archived {
			label += " archived"
		}
		tickets = append(tickets, label)
	}
	if want := []string{"CCP-1 Panel", "OLD-9 Legacy", "CCP-2 Gone archived"}; !slices.Equal(tickets, want) {
		t.Errorf("tickets = %q, want %q", tickets, want)
	}
	if plan.LiveTickets() != 2 || plan.ArchivedTickets() != 1 {
		t.Errorf("counts = %d live, %d archived", plan.LiveTickets(), plan.ArchivedTickets())
	}
	var workstreams []string
	for _, workstream := range plan.Workstreams {
		workstreams = append(workstreams, workstream.Slug+">"+workstream.NewSlug+" "+workstream.Title)
	}
	if want := []string{"api>api API", "ui>ccp-ui Panel UI"}; !slices.Equal(workstreams, want) {
		t.Errorf("workstreams = %q, want %q", workstreams, want)
	}
	if got := plan.Renames(); len(got) != 1 || got["ui"] != "ccp-ui" {
		t.Errorf("renames = %v", got)
	}
	if !slices.Equal(plan.Repos, []string{"/src/ccp"}) {
		t.Errorf("repos added = %q", plan.Repos)
	}
	if !slices.Equal(plan.Retired, []string{"CCP-3"}) {
		t.Errorf("retired = %q", plan.Retired)
	}
	if !slices.Equal(plan.FormerKeys, []string{"CCP", "OLD"}) || !slices.Equal(plan.Keys, []string{"COM", "CCP", "OLD"}) {
		t.Errorf("former keys = %q keys = %q", plan.FormerKeys, plan.Keys)
	}
	if got := rootFiles(t, root); len(got) != len(before) {
		t.Errorf("the preview wrote files: %d before, %d after", len(before), len(got))
	} else {
		for name, content := range before {
			if got[name] != content {
				t.Errorf("the preview changed %s", name)
			}
		}
	}
	// A second preview of an unchanged board has the same token.
	again, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil || again.Token != plan.Token {
		t.Errorf("second token = %q, %v", again.Token, err)
	}
}

// A clashing slug takes the source key's prefix, then a digit when that
// is taken too; digits that would end the slug in 0 are skipped.
func TestPlanProjectMergeRenamesClashingWorkstreams(t *testing.T) {
	t.Parallel()

	root := mergeRoot(t)
	put := func(name, content string) { write(t, filepath.Join(root, filepath.FromSlash(name)), content) }
	// com already has ccp-ui, so ccp's ui becomes ccp-ui-2.
	put("com/workstreams/ccp-ui.md", mergeWorkstream("ccp-ui", "Earlier", ""))
	// ccp's own billing-2.. names are taken in com up to billing's prefixed -9.
	put("ccp/workstreams/billing.md", mergeWorkstream("billing", "Panel billing", ""))
	put("com/workstreams/ccp-billing.md", mergeWorkstream("ccp-billing", "x", ""))
	for _, n := range []string{"2", "3", "4", "5", "6", "7", "8", "9"} {
		put("com/workstreams/ccp-billing-"+n+".md", mergeWorkstream("ccp-billing-"+n, "x"+n, ""))
	}
	// A source workstream already named like a rename keeps its slug, and
	// the rename steps past it.
	put("ccp/workstreams/ccp-api.md", mergeWorkstream("ccp-api", "Own", ""))
	put("com/workstreams/api.md", mergeWorkstream("api", "Commerce API", ""))
	s := open(t, root)
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil {
		t.Fatal(err)
	}
	renames := plan.Renames()
	want := map[string]string{"ui": "ccp-ui-2", "billing": "ccp-billing-11", "api": "ccp-api-2"}
	if len(renames) != len(want) {
		t.Errorf("renames = %v, want %v", renames, want)
	}
	for from, to := range want {
		if renames[from] != to {
			t.Errorf("rename %s = %q, want %q", from, renames[from], to)
		}
	}
	if len(plan.Refusals) != 0 {
		t.Errorf("refusals = %+v", plan.Refusals)
	}
}

func TestMergeSlugStaysValid(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 100)
	slug := mergeSlug("CCP", long, func(string) bool { return false })
	if len(slug) > 100 || !strings.HasPrefix(slug, "ccp-") {
		t.Errorf("slug = %q (%d)", slug, len(slug))
	}
	taken := map[string]bool{}
	slug = mergeSlug("CCP", long, func(candidate string) bool { return taken[candidate] })
	taken[slug] = true
	next := mergeSlug("CCP", long, func(candidate string) bool { return taken[candidate] })
	if len(next) > 100 || next == slug || !strings.HasSuffix(next, "-2") {
		t.Errorf("second slug = %q (%d)", next, len(next))
	}
	for n := 1; n < 25; n++ {
		taken[next] = true
		next = mergeSlug("CCP", long, func(candidate string) bool { return taken[candidate] })
		if strings.HasSuffix(next, "0") || len(next) > 100 {
			t.Errorf("slug %q ends in 0 or is too long", next)
		}
	}
}

func TestPlanProjectMergeRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		source, target string
		setup          func(t *testing.T, s *Store, root string)
		live           LiveSessions
		want           MergeRefusalReason
		mention        string
	}{
		{name: "same project", source: "com", target: "com", want: RefuseSameProject},
		{name: "missing source", source: "nope", target: "com", want: RefuseMissing, mention: "nope"},
		{name: "missing target", source: "ccp", target: "nope", want: RefuseMissing, mention: "nope"},
		{name: "archived source", source: "ccp", target: "com", want: RefuseArchived, mention: "ccp",
			setup: func(t *testing.T, s *Store, _ string) {
				if err := s.ArchiveProject("ccp"); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "archived target", source: "ccp", target: "com", want: RefuseArchived, mention: "com",
			setup: func(t *testing.T, s *Store, _ string) {
				if err := s.ArchiveProject("com"); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "target without a key", source: "ccp", target: "fresh", want: RefuseNoKey, mention: "fresh",
			setup: func(t *testing.T, _ *Store, root string) {
				write(t, filepath.Join(root, "fresh", "project.yaml"), "name: Fresh\n")
			}},
		{name: "session in the source", source: "ccp", target: "com", want: RefuseLiveSession, mention: "claude:abc",
			live: func() ([]LiveSession, error) { return []LiveSession{{Run: "claude:abc", Project: "ccp"}}, nil }},
		{name: "claim on a source ticket", source: "ccp", target: "com", want: RefuseLiveSession, mention: "OLD-9",
			live: func() ([]LiveSession, error) {
				return []LiveSession{{Run: "codex:1", Project: "elsewhere", Claim: "OLD-9"}}, nil
			}},
		{name: "duplicate live id", source: "ccp", target: "com", want: RefuseDuplicateID, mention: "CCP-1",
			setup: func(t *testing.T, _ *Store, root string) {
				write(t, filepath.Join(root, "com", "tickets", "CCP-1-copy", "CCP-1-copy.md"), mergeTicket("CCP-1", "Copy", ""))
			}},
		{name: "duplicate archived id", source: "ccp", target: "com", want: RefuseDuplicateID, mention: "COM-2",
			setup: func(t *testing.T, _ *Store, root string) {
				write(t, filepath.Join(root, "ccp", "tickets", "COM-2-stray", "COM-2-stray.md"), mergeTicket("COM-2", "Stray", ""))
			}},
		{name: "duplicate against a retired id", source: "ccp", target: "com", want: RefuseDuplicateID, mention: "CCP-3",
			setup: func(t *testing.T, _ *Store, root string) {
				write(t, filepath.Join(root, "com", ".archive", "tickets", "CCP-3-back", "CCP-3-back.md"), mergeTicket("CCP-3", "Back", ""))
			}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := mergeRoot(t)
			s := open(t, root)
			if test.setup != nil {
				test.setup(t, s, root)
			}
			before := rootFiles(t, root)
			plan, err := s.PlanProjectMerge(test.source, test.target, test.live)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(refusalReasons(plan), test.want) || plan.Token != "" {
				t.Fatalf("refusals = %+v token = %q, want %s", plan.Refusals, plan.Token, test.want)
			}
			for _, refusal := range plan.Refusals {
				if refusal.Reason == test.want && !strings.Contains(refusal.Message, test.mention) {
					t.Errorf("message %q does not mention %q", refusal.Message, test.mention)
				}
			}
			if got := rootFiles(t, root); len(got) != len(before) {
				t.Errorf("a refused preview wrote files")
			}
		})
	}
}

func TestPlanProjectMergeRefusesInvalidNames(t *testing.T) {
	t.Parallel()

	s := open(t, mergeRoot(t))
	if _, err := s.PlanProjectMerge("../x", "com", nil); !errors.Is(err, ErrInvalidName) {
		t.Errorf("source: %v", err)
	}
	if _, err := s.PlanProjectMerge("ccp", ".archive", nil); !errors.Is(err, ErrInvalidName) {
		t.Errorf("target: %v", err)
	}
}

func TestPlanProjectMergeReportsAFailingSessionCheck(t *testing.T) {
	t.Parallel()

	s := open(t, mergeRoot(t))
	boom := errors.New("events unreadable")
	if _, err := s.PlanProjectMerge("ccp", "com", func() ([]LiveSession, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

// The token changes when anything the merge would move or check changes,
// in either project.
func TestPlanProjectMergeTokenCoversBothProjects(t *testing.T) {
	t.Parallel()

	changes := map[string]func(root string){
		"source ticket edited": func(root string) {
			write(t, filepath.Join(root, "ccp", "tickets", "CCP-1-panel", "CCP-1-panel.md"), mergeTicket("CCP-1", "Panel v2", ""))
		},
		"source attachment added": func(root string) {
			write(t, filepath.Join(root, "ccp", "tickets", "CCP-1-panel", "files", "more.log"), "log")
		},
		"source archived ticket added": func(root string) {
			write(t, filepath.Join(root, "ccp", ".archive", "tickets", "CCP-5-x", "CCP-5-x.md"), mergeTicket("CCP-5", "X", ""))
		},
		"source workstream edited": func(root string) {
			write(t, filepath.Join(root, "ccp", "workstreams", "api.md"), mergeWorkstream("api", "API v2", ""))
		},
		"source project.yaml edited": func(root string) {
			write(t, filepath.Join(root, "ccp", "project.yaml"), "key: CCP\nnext_id: 4\n")
		},
		"target ticket added": func(root string) {
			write(t, filepath.Join(root, "com", "tickets", "COM-3-new", "COM-3-new.md"), mergeTicket("COM-3", "New", ""))
		},
		"target workstream added": func(root string) {
			write(t, filepath.Join(root, "com", "workstreams", "api.md"), mergeWorkstream("api", "Commerce API", ""))
		},
		"target project.yaml edited": func(root string) {
			write(t, filepath.Join(root, "com", "project.yaml"), "key: COM\nnext_id: 3\nrepos: [/src/ccp]\n")
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := mergeRoot(t)
			s := open(t, root)
			before, err := s.PlanProjectMerge("ccp", "com", nil)
			if err != nil {
				t.Fatal(err)
			}
			change(root)
			after, err := s.PlanProjectMerge("ccp", "com", nil)
			if err != nil {
				t.Fatal(err)
			}
			if after.Token == "" || after.Token == before.Token {
				t.Errorf("token did not change: %q", after.Token)
			}
		})
	}
	// The source's event log is not part of it: agents' activity elsewhere
	// must not make every preview stale.
	root := mergeRoot(t)
	s := open(t, root)
	before, _ := s.PlanProjectMerge("ccp", "com", nil)
	write(t, filepath.Join(root, "ccp", ".flashheart", "events", "2026-10-06.jsonl"), "{}\n")
	write(t, filepath.Join(root, "com", ".flashheart", "events", "2026-10-06.jsonl"), "{}\n")
	if after, _ := s.PlanProjectMerge("ccp", "com", nil); after.Token != before.Token {
		t.Error("an event log changed the token")
	}
}

// What the merge leaves behind (files Flashheart does not know in the
// source folder) and workstream titles the projects share are listed.
func TestPlanProjectMergeWarns(t *testing.T) {
	t.Parallel()

	root := mergeRoot(t)
	write(t, filepath.Join(root, "ccp", "notes.txt"), "mine")
	write(t, filepath.Join(root, "ccp", "workstreams", "money.md"), mergeWorkstream("money", "billing", ""))
	s := open(t, root)
	plan, err := s.PlanProjectMerge("ccp", "com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(plan.Left, "notes.txt") || slices.Contains(plan.Left, "project.yaml") || slices.Contains(plan.Left, ".flashheart") {
		t.Errorf("left = %q", plan.Left)
	}
	if !slices.ContainsFunc(plan.Warnings, func(w string) bool { return strings.Contains(w, "billing") }) {
		t.Errorf("warnings = %q", plan.Warnings)
	}
}
