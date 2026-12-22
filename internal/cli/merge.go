package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os/user"
	"slices"
	"strings"
	"time"

	"github.com/rztaylor/flashheart/internal/board"
	"github.com/rztaylor/flashheart/internal/events"
	"github.com/rztaylor/flashheart/internal/hooks"
	"github.com/rztaylor/flashheart/internal/livesessions"
	"github.com/rztaylor/flashheart/internal/runs"
	"github.com/rztaylor/flashheart/internal/store"
)

type mergeFlags struct {
	yes, dryRun bool
}

// runMerge merges one project into another from the command line
// (PRJ-7, FH-208): it prints the store's preview, the one the board's
// Merge into… dialog shows, then merges with the preview's token when the
// person says yes in a terminal or passes --yes. --dry-run only shows. A
// refused plan, a board changed since the preview, or no terminal to ask
// in without --yes exits 1 with the reason on stderr and changes nothing.
func runMerge(_ context.Context, env *environment, flags *flag.FlagSet, globals *globalFlags) error {
	switch {
	case flags.NArg() < 2:
		return usageError{"merge needs two projects: flashheart merge <source> <target>"}
	case flags.NArg() > 2:
		return usageError{"merge takes two projects, the source and the target"}
	case env.merge.dryRun && env.merge.yes:
		return usageError{"--dry-run and --yes cannot be used together: --dry-run only shows the preview, --yes merges"}
	}
	root, err := resolveRoot(globals, env.deps)
	if err != nil {
		return err
	}
	files, err := store.Open(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("board root %s does not exist", root)
		}
		return err
	}
	defer files.Close()
	settings, err := files.ReadConfig()
	if err != nil {
		return err
	}
	// A merge cut short is finished first (FH-205), as serve does, so the
	// preview reads the board it left.
	history := events.History{Activity: hooks.CombineActivity}
	journal, err := files.ResumeMerge(history)
	if err != nil {
		return fmt.Errorf("an unfinished project merge could not be finished: %w", err)
	}
	if journal != nil {
		fmt.Fprintf(env.stderr, "flashheart: finished merging %s into %s, which was cut short\n", journal.Source, journal.Target)
	}
	heads, err := files.ReadHeads()
	if err != nil {
		return err
	}
	source, err := mergeProjectArg(heads, flags.Arg(0))
	if err != nil {
		return err
	}
	target, err := mergeProjectArg(heads, flags.Arg(1))
	if err != nil {
		return err
	}
	live := livesessions.For(files, events.New(files), runs.SettingsFor(settings.QuietMinutes, settings.LeaseMinutes), time.Now)
	plan, err := files.PlanProjectMerge(source, target, live)
	if err != nil {
		return err
	}
	if plan.Refused() {
		return mergeRefusal(plan, plan.Refusals)
	}
	again := "flashheart merge " + source + " " + target
	writeMergePreview(env.stdout, plan)
	interactive := env.deps.Interactive != nil && env.deps.Interactive()
	switch {
	case env.merge.dryRun:
		fmt.Fprintf(env.stdout, "\nNothing was changed (--dry-run). Run %s to merge.\n", again)
		return nil
	case !env.merge.yes && !interactive:
		return fmt.Errorf("nothing was merged: merge asks before it merges, and there is no terminal to ask in; run %s --yes to merge", again)
	case !env.merge.yes && !confirm(env.deps.Stdin, env.stderr, fmt.Sprintf("Merge %s into %s? [y/N] ", displayName(plan.SourceDisplayName, source), displayName(plan.TargetDisplayName, target))):
		fmt.Fprintln(env.stdout, "Nothing was changed.")
		return nil
	}
	person := settings.Answerer(user.Current)
	done, err := files.As(person).MergeProject(source, target, plan.Token, live, history)
	var refused *store.MergeRefusedError
	switch {
	case errors.As(err, &refused):
		return mergeRefusal(plan, refused.Refusals)
	case errors.Is(err, store.ErrConflict):
		return fmt.Errorf("nothing was merged: the board changed since the preview; run %s again to see it", again)
	case err != nil:
		return err
	}
	fmt.Fprintf(env.stdout, "\nMerged %s into %s: %s moved; %s owns the keys %s.\n",
		displayName(done.SourceDisplayName, source), displayName(done.TargetDisplayName, target),
		mergeMoved(done), displayName(done.TargetDisplayName, target), strings.Join(done.Keys, ", "))
	return nil
}

// mergeProjectArg resolves a project named on the command line as the
// MCP project argument is: its folder name, else its key (one of its own)
// or a former key, in any case. A name that matches no live project is
// passed on, so the preview says why it cannot be merged (archived or
// missing).
func mergeProjectArg(heads board.Board, value string) (string, error) {
	value = strings.TrimSpace(value)
	for _, project := range heads.Projects {
		if project.Name == value {
			return value, nil
		}
	}
	var matches []string
	for _, project := range heads.Projects {
		ownKey := strings.EqualFold(project.Key, value) && (!project.KeyDerived || project.OwnsIDs())
		formerKey := slices.ContainsFunc(project.FormerKeys, func(key string) bool { return strings.EqualFold(key, value) })
		if ownKey || formerKey {
			matches = append(matches, project.Name)
		}
	}
	switch {
	case len(matches) > 1:
		return "", fmt.Errorf("%s is the key of more than one project (%s); name the project by its folder", value, strings.Join(matches, ", "))
	case len(matches) == 1:
		return matches[0], nil
	case !store.ValidProject(value):
		return "", fmt.Errorf("there is no project called %q", value)
	}
	return value, nil
}

// mergeRefusal is a refused plan's reasons on one line.
func mergeRefusal(plan store.MergePlan, refusals []store.MergeRefusal) error {
	messages := make([]string, 0, len(refusals))
	for _, refusal := range refusals {
		messages = append(messages, refusal.Message)
	}
	return fmt.Errorf("%s cannot be merged into %s: %s",
		displayName(plan.SourceDisplayName, plan.Source), displayName(plan.TargetDisplayName, plan.Target), strings.Join(messages, "; "))
}

func displayName(name, fallback string) string {
	if name == "" {
		return fallback
	}
	return name
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// mergeMoved says what the merge moves: its tickets, archived ones apart,
// and its workstreams.
func mergeMoved(plan store.MergePlan) string {
	moved := plural(plan.LiveTickets(), "ticket", "tickets")
	if archived := plan.ArchivedTickets(); archived > 0 {
		moved += " and " + plural(archived, "archived ticket", "archived tickets")
	}
	return moved + " and " + plural(len(plan.Workstreams), "workstream", "workstreams")
}

// writeMergePreview prints the plan as the board's MergePreview words it:
// what moves, the keys the target will own, workstreams renamed,
// repositories added, the badge the target takes, files kept, warnings,
// and that the merge cannot be undone.
func writeMergePreview(w io.Writer, plan store.MergePlan) {
	source := displayName(plan.SourceDisplayName, plan.Source)
	target := displayName(plan.TargetDisplayName, plan.Target)
	fmt.Fprintf(w, "Merge %s (%s) into %s (%s)\n\n", source, plan.Source, target, plan.Target)
	fmt.Fprintln(w, fmt.Sprintf("Merging moves %s from %s into %s, with their files, reviews and history. Ticket ids stay as they are: %s will own the keys %s, and new tickets get %s ids.",
		mergeMoved(plan), source, target, target, strings.Join(plan.Keys, ", "), plan.TargetKey))
	var renamed []string
	for _, workstream := range plan.Workstreams {
		if workstream.NewSlug != workstream.Slug {
			renamed = append(renamed, fmt.Sprintf("%s: %s becomes %s", workstream.Title, workstream.Slug, workstream.NewSlug))
		}
	}
	writeMergeList(w, "Workstreams renamed", "", renamed)
	writeMergeList(w, "Repositories added", "", plan.Repos)
	if plan.Image != "" {
		fmt.Fprintf(w, "\n%s has no badge picture, so it takes %s's.\n", target, source)
	}
	writeMergeList(w, "Files kept",
		fmt.Sprintf("These other files in %s's folder move to %s in the board folder.", source, plan.KeptIn),
		plan.Kept)
	for _, warning := range plan.Warnings {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Warning: "+warning)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, fmt.Sprintf("%s is then gone from the board: its folder is removed and a merge cannot be undone.", source))
}

func writeMergeList(w io.Writer, title, note string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(w, "\n%s:\n", title)
	if note != "" {
		fmt.Fprintf(w, "  %s\n", note)
	}
	for _, item := range items {
		fmt.Fprintf(w, "  %s\n", item)
	}
}
