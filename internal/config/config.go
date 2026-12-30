package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/user"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// FormatVersion is the board format version this build reads and writes;
// format 1 (column folders) is no longer read (D55).
const FormatVersion = 2

// ErrNewerVersion reports a root written by a newer Flashheart.
var ErrNewerVersion = errors.New("board root format is newer than this flashheart")

// Theme values for UI.Theme.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// Density values for UI.Density.
const (
	DensityCompact  = "compact"
	DensityNormal   = "normal"
	DensityDetailed = "detailed"
)

// Editor values for UI.Editor: how a section opens for editing (FH-16).
const (
	EditorFormatted = "formatted"
	EditorMarkdown  = "markdown"
)

// ProjectNames values for UI.ProjectNames: how the rail shows full project
// names (FH-232).
const (
	ProjectNamesList = "list"
	ProjectNamesWave = "wave"
)

// OlderAfterMonth is the usual UI.OlderAfter: a project with no changes for
// 30 days is an older one (FH-230, FH-234).
const OlderAfterMonth = "30d"

var (
	themes        = []string{ThemeSystem, ThemeLight, ThemeDark}
	editors       = []string{EditorFormatted, EditorMarkdown}
	projectNames  = []string{ProjectNamesList, ProjectNamesWave}
	olderAfters   = []string{"7d", "14d", OlderAfterMonth, "90d", "365d"}
	densities     = []string{DensityCompact, DensityNormal, DensityDetailed}
	hiddenColumns = []string{"backlog"}
	colourBys     = []string{"type", "priority", "age", "none"}
	views         = []string{"", "board", "overview", "workstreams", "table"}
	states        = []string{"", "all", "blocked", "unblocked", "repair", "working", "rejected"}
	ages          = []string{"today", "week", "older"}
	scopeName     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,254}$`)
	// workstreamSlug is the board's workstream slug rule (board-format.md).
	workstreamSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)
)

// Choices lists the values each UI setting accepts, by its name in the
// API's preferences (CFG-2), so the frontend's copies can be checked
// against them (FH-97). The lists are copies.
func Choices() map[string][]string {
	return map[string][]string{
		"theme": slices.Clone(themes), "density": slices.Clone(densities), "colourBy": slices.Clone(colourBys),
		"editor": slices.Clone(editors), "projectNames": slices.Clone(projectNames), "olderAfter": slices.Clone(olderAfters), "hiddenColumns": slices.Clone(hiddenColumns),
		"view": slices.Clone(views), "state": slices.Clone(states), "age": slices.Clone(ages),
	}
}

// Config is the global configuration (CFG-1, CFG-2).
type Config struct {
	Version            int  `yaml:"version"`
	AutoCreateProjects bool `yaml:"auto_create_projects"`
	QuietMinutes       int  `yaml:"quiet_minutes"`
	// LeaseMinutes is how long a claim outlives its run's activity.
	LeaseMinutes int `yaml:"lease_minutes"`
	// ActivitySeconds is the least time between a run's activity records
	// (agent-protocol §3): its tool results in between are counted, not
	// recorded one by one.
	ActivitySeconds int `yaml:"activity_seconds"`
	// EnforceHandoff blocks a stop once for a checkpoint (HOOK-6); a
	// project's settings.enforce_handoff overrides it.
	EnforceHandoff     bool        `yaml:"enforce_handoff"`
	EventRetentionDays int         `yaml:"event_retention_days"`
	DoneColumnLimit    int         `yaml:"done_column_limit"`
	Attachments        Attachments `yaml:"attachments"`
	UI                 UI          `yaml:"ui"`
	// UserName is who answers agents' questions from the board (RUN-8);
	// empty means the computer account's name.
	UserName string `yaml:"user_name"`
}

// Answerer is the name an answer from the board is recorded under: the
// configured user_name, else the account's full name, else its login.
func (c Config) Answerer(account func() (*user.User, error)) string {
	if name := strings.TrimSpace(c.UserName); name != "" {
		return name
	}
	if current, err := account(); err == nil && current != nil {
		if name := strings.TrimSpace(current.Name); name != "" {
			return name
		}
		if login := strings.TrimSpace(current.Username); login != "" {
			return login
		}
	}
	return "the user"
}

// Attachments holds attachment limits.
type Attachments struct {
	MaxBytes int64 `yaml:"max_bytes"`
}

// UI holds interface preferences saved through the backend (CFG-2).
type UI struct {
	// The virtual_columns setting of earlier versions is ignored: Needs you
	// and Agent working became filters (FH-42, FH-44).
	Theme    string `yaml:"theme"`
	Density  string `yaml:"density"`
	ColourBy string `yaml:"colour_by"`
	// HiddenColumns lists the real columns hidden from the Board; only the
	// Backlog can be hidden (FH-41).
	HiddenColumns []string `yaml:"hidden_columns"`
	// Editor is how the ticket page's section editor opens: formatted (a
	// live preview) or markdown (the text as written; FH-16).
	Editor string `yaml:"editor"`
	// ProjectNames is how full names come out of the project rail: list, the
	// rail sliding out with all of them, or wave, those around the mouse
	// (FH-232).
	ProjectNames string `yaml:"project_names"`
	// OlderAfter is how long a project goes without changes before it moves
	// from the rail to the older projects: 7, 14, 30, 90 or 365 days, as
	// 30d (FH-234).
	OlderAfter string `yaml:"older_projects_after"`
	// Scopes remembers the view and filters per project name, or "all" for
	// All projects (VIEW-7).
	Scopes map[string]Scope `yaml:"scopes,omitempty"`
	// ExpandedWorkstreams lists, per project name, the finished workstreams
	// the user expanded on the Workstreams view; the others show collapsed
	// (FH-68).
	ExpandedWorkstreams map[string][]string `yaml:"expanded_workstreams,omitempty"`
}

// Scope is the remembered view and filters of one project or All projects.
// The hide_later flag of earlier versions is ignored (FH-39).
type Scope struct {
	View       string `yaml:"view,omitempty" json:"view"`
	Type       Choice `yaml:"type,omitempty" json:"type"`
	Priority   Choice `yaml:"priority,omitempty" json:"priority"`
	Workstream Choice `yaml:"workstream,omitempty" json:"workstream"`
	Age        Choice `yaml:"age,omitempty" json:"age"`
	State      string `yaml:"state,omitempty" json:"state"`
}

// Choice is one filter dimension: the values shown only (Include) and the
// values hidden (Exclude).
type Choice struct {
	Include []string `yaml:"include,flow,omitempty" json:"include"`
	Exclude []string `yaml:"exclude,flow,omitempty" json:"exclude"`
}

// UnmarshalYAML also reads the single value of earlier versions as one
// included value.
func (c *Choice) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		var value string
		if err := node.Decode(&value); err != nil {
			return err
		}
		*c = Choice{}
		if value != "" {
			c.Include = []string{value}
		}
		return nil
	}
	type plain Choice
	return node.Decode((*plain)(c))
}

// MarshalJSON writes empty lists rather than null, so the browser always
// reads two lists.
func (c Choice) MarshalJSON() ([]byte, error) {
	type plain Choice
	return json.Marshal(plain{Include: orEmpty(c.Include), Exclude: orEmpty(c.Exclude)})
}

func orEmpty(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// Defaults returns the documented defaults.
func Defaults() Config {
	return Config{
		Version:            FormatVersion,
		AutoCreateProjects: true,
		QuietMinutes:       10,
		LeaseMinutes:       30,
		ActivitySeconds:    60,
		EventRetentionDays: 90,
		DoneColumnLimit:    20,
		Attachments:        Attachments{MaxBytes: 20 << 20},
		UI:                 UI{Theme: ThemeSystem, Density: DensityNormal, ColourBy: "type", HiddenColumns: []string{}, Editor: EditorFormatted, ProjectNames: ProjectNamesList, OlderAfter: OlderAfterMonth},
	}
}

// Parse decodes config.yaml content over the defaults and validates it.
// Unknown keys are ignored here and preserved by writers.
func Parse(data []byte) (Config, error) {
	config := Defaults()
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return Config{}, fmt.Errorf("parse config.yaml: %w", err)
	}
	if len(document.Content) == 0 {
		return config, nil
	}
	if root := document.Content[0]; root.Kind != yaml.MappingNode {
		return Config{}, fmt.Errorf("parse config.yaml: line %d: expected a mapping of settings", root.Line)
	}
	if err := document.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("parse config.yaml: %w", err)
	}
	// The Overview replaced the Agents view (D32); a remembered Agents view
	// opens the Overview and is saved as it when preferences next change.
	for name, scope := range config.UI.Scopes {
		if scope.View == "agents" {
			scope.View = "overview"
			config.UI.Scopes[name] = scope
		}
	}
	return config, config.validate()
}

func (c Config) validate() error {
	var problems []string
	if c.Version > FormatVersion {
		return fmt.Errorf("%w: board root uses format version %d; this flashheart understands version %d", ErrNewerVersion, c.Version, FormatVersion)
	}
	if c.Version < FormatVersion {
		problems = append(problems, fmt.Sprintf("version must be %d", FormatVersion))
	}
	atLeastOne := func(name string, value int64) {
		if value < 1 {
			problems = append(problems, name+" must be at least 1")
		}
	}
	atLeastOne("quiet_minutes", int64(c.QuietMinutes))
	atLeastOne("lease_minutes", int64(c.LeaseMinutes))
	atLeastOne("activity_seconds", int64(c.ActivitySeconds))
	atLeastOne("event_retention_days", int64(c.EventRetentionDays))
	atLeastOne("done_column_limit", int64(c.DoneColumnLimit))
	atLeastOne("attachments.max_bytes", c.Attachments.MaxBytes)
	if name := c.UserName; utf8.RuneCountInString(name) > 80 || strings.ContainsFunc(name, unicode.IsControl) {
		problems = append(problems, "user_name must be one line of at most 80 characters")
	}
	problems = append(problems, c.UI.problems()...)
	if len(problems) > 0 {
		return errors.New("invalid config.yaml: " + strings.Join(problems, "; "))
	}
	return nil
}

// maxChoiceValues bounds each list of a remembered filter.
const maxChoiceValues = 100

// maxExpandedWorkstreams bounds each project's list of expanded workstreams.
const maxExpandedWorkstreams = 500

func (c Choice) values() []string {
	return append(slices.Clone(c.Include), c.Exclude...)
}

func (u UI) problems() []string {
	var problems []string
	oneOf := func(name, value string, allowed []string) {
		if !slices.Contains(allowed, value) {
			problems = append(problems, fmt.Sprintf("%s %q must be one of %s", name, value, strings.Join(slices.DeleteFunc(slices.Clone(allowed), func(v string) bool { return v == "" }), ", ")))
		}
	}
	oneOf("ui.theme", u.Theme, themes)
	oneOf("ui.density", u.Density, densities)
	oneOf("ui.colour_by", u.ColourBy, colourBys)
	oneOf("ui.editor", u.Editor, editors)
	oneOf("ui.project_names", u.ProjectNames, projectNames)
	oneOf("ui.older_projects_after", u.OlderAfter, olderAfters)
	for _, column := range u.HiddenColumns {
		oneOf("ui.hidden_columns", column, hiddenColumns)
	}
	for name, slugs := range u.ExpandedWorkstreams {
		if !scopeName.MatchString(name) || strings.Contains(name, "..") {
			problems = append(problems, fmt.Sprintf("ui.expanded_workstreams %q is not a project name", name))
			continue
		}
		if len(slugs) > maxExpandedWorkstreams {
			problems = append(problems, fmt.Sprintf("ui.expanded_workstreams.%s lists more than %d workstreams", name, maxExpandedWorkstreams))
			continue
		}
		for _, slug := range slugs {
			if !workstreamSlug.MatchString(slug) {
				problems = append(problems, fmt.Sprintf("ui.expanded_workstreams.%s %q is not a workstream slug", name, slug))
			}
		}
	}
	for name, scope := range u.Scopes {
		if !scopeName.MatchString(name) || strings.Contains(name, "..") {
			problems = append(problems, fmt.Sprintf("ui.scopes %q is not a project name", name))
			continue
		}
		oneOf("ui.scopes."+name+".view", scope.View, views)
		oneOf("ui.scopes."+name+".state", scope.State, states)
		for _, value := range scope.Age.values() {
			oneOf("ui.scopes."+name+".age", value, ages)
		}
		for _, choice := range []Choice{scope.Type, scope.Priority, scope.Workstream, scope.Age} {
			if len(choice.Include) > maxChoiceValues || len(choice.Exclude) > maxChoiceValues {
				problems = append(problems, fmt.Sprintf("ui.scopes.%s has a filter of more than %d values", name, maxChoiceValues))
			}
			for _, value := range choice.values() {
				if len(value) > 200 {
					problems = append(problems, "ui.scopes."+name+" has a filter longer than 200 characters")
				}
			}
		}
	}
	return problems
}
