package config

import (
	"slices"
	"testing"
)

// TestUIRenameWorkstream: a workstream's rename rewrites its project's
// filter choices and expanded list, a slug already listed is not doubled,
// another project's and All projects' choices stay, and the UI it was
// given is left as it was (FH-170).
func TestUIRenameWorkstream(t *testing.T) {
	t.Parallel()

	ui := UI{
		Theme: "dark",
		Scopes: map[string]Scope{
			"alpha": {View: "board", Workstream: Choice{Include: []string{"board-ui", "board"}, Exclude: []string{"x"}}},
			"all":   {Workstream: Choice{Exclude: []string{"board-ui"}}},
		},
		ExpandedWorkstreams: map[string][]string{"alpha": {"a", "board-ui"}, "beta": {"board-ui"}},
	}
	next, changed := ui.RenameWorkstream("alpha", "board-ui", "board")
	if !changed {
		t.Fatal("not changed")
	}
	if got := next.Scopes["alpha"]; !slices.Equal(got.Workstream.Include, []string{"board"}) || !slices.Equal(got.Workstream.Exclude, []string{"x"}) || got.View != "board" {
		t.Errorf("alpha = %+v", got)
	}
	if got := next.Scopes["all"].Workstream.Exclude; !slices.Equal(got, []string{"board-ui"}) {
		t.Errorf("all = %v, want it kept", got)
	}
	if got := next.ExpandedWorkstreams["alpha"]; !slices.Equal(got, []string{"a", "board"}) {
		t.Errorf("alpha expanded = %v", got)
	}
	if got := next.ExpandedWorkstreams["beta"]; !slices.Equal(got, []string{"board-ui"}) {
		t.Errorf("beta expanded = %v, want it kept", got)
	}
	if next.Theme != "dark" {
		t.Errorf("theme = %q", next.Theme)
	}
	if got := ui.Scopes["alpha"].Workstream.Include; !slices.Equal(got, []string{"board-ui", "board"}) {
		t.Errorf("the original scope changed: %v", got)
	}
	if got := ui.ExpandedWorkstreams["alpha"]; !slices.Equal(got, []string{"a", "board-ui"}) {
		t.Errorf("the original expanded list changed: %v", got)
	}
	if _, changed := ui.RenameWorkstream("gamma", "board-ui", "board"); changed {
		t.Error("a project with no preferences changed")
	}
	if _, changed := ui.RenameWorkstream("alpha", "offline", "away"); changed {
		t.Error("a slug no preference names changed them")
	}
}

// TestUIMergeProject: a merged project's preferences move to the target
// with its renamed workstreams (FH-205): its expanded list joins the
// target's, its scope is taken only when the target has none, and its
// own entries go. The UI it was given is left as it was.
func TestUIMergeProject(t *testing.T) {
	t.Parallel()

	ui := UI{
		Scopes: map[string]Scope{
			"ccp": {View: "table", Workstream: Choice{Include: []string{"ui", "api"}}},
			"all": {Workstream: Choice{Exclude: []string{"ui"}}},
		},
		ExpandedWorkstreams: map[string][]string{"ccp": {"ui", "api"}, "com": {"ui", "billing"}},
	}
	renames := map[string]string{"ui": "ccp-ui"}
	next, changed := ui.MergeProject("ccp", "com", renames)
	if !changed {
		t.Fatal("not changed")
	}
	if _, ok := next.Scopes["ccp"]; ok {
		t.Error("the source's scope stayed")
	}
	if got := next.Scopes["com"]; got.View != "table" || !slices.Equal(got.Workstream.Include, []string{"ccp-ui", "api"}) {
		t.Errorf("com scope = %+v", got)
	}
	if got := next.Scopes["all"].Workstream.Exclude; !slices.Equal(got, []string{"ui"}) {
		t.Errorf("all = %v, want it kept", got)
	}
	if _, ok := next.ExpandedWorkstreams["ccp"]; ok {
		t.Error("the source's expanded list stayed")
	}
	if got := next.ExpandedWorkstreams["com"]; !slices.Equal(got, []string{"ui", "billing", "ccp-ui", "api"}) {
		t.Errorf("com expanded = %v", got)
	}
	if _, ok := ui.Scopes["ccp"]; !ok || len(ui.ExpandedWorkstreams["com"]) != 2 {
		t.Error("the original preferences changed")
	}

	// The target's own scope is kept.
	ui.Scopes["com"] = Scope{View: "board"}
	next, _ = ui.MergeProject("ccp", "com", renames)
	if got := next.Scopes["com"]; got.View != "board" || len(got.Workstream.Include) != 0 {
		t.Errorf("com scope = %+v, want the target's own", got)
	}
	if _, changed := (UI{}).MergeProject("ccp", "com", renames); changed {
		t.Error("preferences without the source changed")
	}
}
