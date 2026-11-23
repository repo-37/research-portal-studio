// Package components is the embedded Monograph component vault.
//
// The vault is a directory of HTML fragments compiled into the binary with
// //go:embed, plus the theme document that carries the density and layout
// tokens the fragments read. Render is the whole interface: a component name
// and its props go in, one HTML fragment comes out. Callers never see the
// embedded filesystem, the catalog, or the interpolation syntax. See
// docs/dev/ARCHITECTURE.md section 2 stage 4 and section 4.
//
// Template syntax, deliberately minimal:
//
//	{{name}}            substituted with the prop, HTML-escaped unless the
//	                    param is declared Markup
//	{{?name}}...{{/name}}  the block survives only when the prop is non-empty,
//	                    which is how optional zones and captions disappear
//
// Unknown props are ignored so a caller can pass a superset of arguments.
// Unknown placeholders are a template defect and surface as an error.
package components

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"
)

// vault is the component vault. Every name listed is part of the binary at
// link time, so a missing file is a build failure rather than a runtime one.
//
//go:embed theme.json thesis_card.html metric_delta.html shell_3_zone.html dashboard_grid.html project_hero.html mobile_sheet.html section_stepper.html roadmap_horizontal.html figure_grid.html interactive_viewport.html
var vault embed.FS

// ThemeFile is the vault member holding the theme document.
const ThemeFile = "theme.json"

// Param documents one component prop.
type Param struct {
	// Name is the placeholder name, without braces. Underscore spelling,
	// because a template is not a CSS class.
	Name string
	// Required params must be non-empty or Render fails.
	Required bool
	// Markup params carry HTML and pass through unescaped. Everything else
	// is escaped, so a study title containing "<" cannot break the page.
	Markup bool
	// Values, when set, is the closed set the prop must belong to.
	Values []string
	// Description is what docs and MCP tool schemas print.
	Description string
}

// Component is one vault entry: a name, the fragment it renders, and the
// props that fragment consumes.
type Component struct {
	// Name is the lookup key in hyphen spelling.
	Name string
	// File is the vault member, underscore spelling.
	File string
	// Summary is one line describing the fragment.
	Summary string
	// Params lists every placeholder the fragment uses, in reading order.
	Params []Param
}

// catalog is the vault index. Adding a fragment means adding its //go:embed
// name above and one entry here.
var catalog = []Component{
	{
		Name:    "thesis-card",
		File:    "thesis_card.html",
		Summary: "Opens a study with its one-sentence claim and the evidence that carries it.",
		Params: []Param{
			{Name: "title", Required: true, Description: "Study title."},
			{Name: "thesis", Required: true, Description: "The single claim the study defends."},
			{Name: "evidence", Required: true, Description: "The measurement or source that carries the claim."},
			{Name: "source", Description: "Optional citation line."},
		},
	},
	{
		Name:    "metric-delta",
		File:    "metric_delta.html",
		Summary: "One measured quantity with its change and direction.",
		Params: []Param{
			{Name: "label", Required: true, Description: "What is being measured."},
			{Name: "value", Required: true, Description: "The measured value, unit included."},
			{Name: "delta", Required: true, Description: "The change against the reference run."},
			{Name: "direction", Required: true, Values: []string{"up", "down", "flat"}, Description: "Direction of the change."},
			{Name: "context", Description: "Optional reference run, baseline, or caveat."},
		},
	},
	{
		Name:    "shell-3-zone",
		File:    "shell_3_zone.html",
		Summary: "Three-zone reader shell: navigation, the study body, and the inspector.",
		Params: []Param{
			{Name: "title", Required: true, Description: "Study title rendered as the page heading."},
			{Name: "content", Required: true, Markup: true, Description: "Compiled study body."},
			{Name: "sidebar", Required: true, Markup: true, Description: "Navigation markup for the left zone."},
			{Name: "inspector", Markup: true, Description: "Optional right zone: outline, sources, metadata."},
			{Name: "kicker", Description: "Optional eyebrow above the title, e.g. the study series."},
			{Name: "tokens", Markup: true, Description: "Optional :root custom property block synthesized from the theme."},
		},
	},
	{
		Name:    "dashboard-grid",
		File:    "dashboard_grid.html",
		Summary: "High-density multi-lane research dashboard grid for portfolio overviews.",
		Params: []Param{
			{Name: "title", Required: true, Description: "Dashboard main headline."},
			{Name: "kicker", Required: true, Description: "Eyebrow tag or lab identifier."},
			{Name: "content", Required: true, Markup: true, Description: "Multi-lane research cards and study lists."},
			{Name: "lead", Description: "Optional subheader narrative."},
			{Name: "metrics", Markup: true, Description: "Optional key metric strip markup."},
		},
	},
	{
		Name:    "project-hero",
		File:    "project_hero.html",
		Summary: "Project overview cover banner with status, version, and author metadata.",
		Params: []Param{
			{Name: "title", Required: true, Description: "Project or study title."},
			{Name: "category", Required: true, Description: "Domain badge or track name."},
			{Name: "lead", Required: true, Description: "Lead abstract summary."},
			{Name: "status", Required: true, Description: "Current lifecycle state (e.g., Active, Complete)."},
			{Name: "version", Description: "Optional version or release tag."},
			{Name: "author", Description: "Optional primary author or lab team."},
		},
	},
	{
		Name:    "mobile-sheet",
		File:    "mobile_sheet.html",
		Summary: "Responsive slide-up bottom sheet drawer for mobile viewports.",
		Params: []Param{
			{Name: "id", Required: true, Description: "DOM element id for JavaScript toggling."},
			{Name: "title", Required: true, Description: "Drawer header title."},
			{Name: "content", Required: true, Markup: true, Description: "Drawer body contents."},
		},
	},
	{
		Name:    "section-stepper",
		File:    "section_stepper.html",
		Summary: "Sequential study pagination footer with previous and next actions.",
		Params: []Param{
			{Name: "prev_url", Description: "URL of the previous study."},
			{Name: "prev_title", Description: "Title of the previous study."},
			{Name: "next_url", Description: "URL of the next study."},
			{Name: "next_title", Description: "Title of the next study."},
		},
	},
	{
		Name:    "roadmap-horizontal",
		File:    "roadmap_horizontal.html",
		Summary: "Three-step horizontal validation milestone pipeline.",
		Params: []Param{
			{Name: "title", Description: "Roadmap section title."},
			{Name: "step1_status", Required: true, Description: "Status of step 1."},
			{Name: "step1_title", Required: true, Description: "Title of step 1."},
			{Name: "step1_desc", Required: true, Description: "Description of step 1."},
			{Name: "step2_status", Required: true, Description: "Status of step 2."},
			{Name: "step2_title", Required: true, Description: "Title of step 2."},
			{Name: "step2_desc", Required: true, Description: "Description of step 2."},
			{Name: "step3_status", Required: true, Description: "Status of step 3."},
			{Name: "step3_title", Required: true, Description: "Title of step 3."},
			{Name: "step3_desc", Required: true, Description: "Description of step 3."},
		},
	},
	{
		Name:    "figure-grid",
		File:    "figure_grid.html",
		Summary: "Three-column analytical figure comparison grid.",
		Params: []Param{
			{Name: "col1_title", Required: true, Description: "Title for column 1."},
			{Name: "col1_content", Required: true, Markup: true, Description: "Content/chart for column 1."},
			{Name: "col2_title", Required: true, Description: "Title for column 2."},
			{Name: "col2_content", Required: true, Markup: true, Description: "Content/chart for column 2."},
			{Name: "col3_title", Required: true, Description: "Title for column 3."},
			{Name: "col3_content", Required: true, Markup: true, Description: "Content/chart for column 3."},
		},
	},
	{
		Name:    "interactive-viewport",
		File:    "interactive_viewport.html",
		Summary: "16:9 stage viewport for sensor recordings and visual feeds.",
		Params: []Param{
			{Name: "title", Required: true, Description: "Feed title."},
			{Name: "feed_caption", Required: true, Description: "Feed caption or placeholder text."},
			{Name: "footer_label", Required: true, Description: "Footer status text."},
			{Name: "metrics", Required: true, Description: "Stream telemetry or metrics summary."},
		},
	},
}

// List returns the vault index in name order.
func List() []Component {
	out := make([]Component, len(catalog))
	copy(out, catalog)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	for i := range out {
		out[i].Params = append([]Param(nil), out[i].Params...)
	}
	return out
}

// Spec looks a component up by name, accepting the underscore spelling an MCP
// tool name produces (render_thesis_card).
func Spec(name string) (Component, bool) {
	name = normalizeName(name)
	for _, component := range catalog {
		if component.Name == name {
			component.Params = append([]Param(nil), component.Params...)
			return component, true
		}
	}
	return Component{}, false
}

// Render interpolates props into a component fragment.
//
// A prop is looked up under its underscore name first, then its hyphen
// spelling, so both thesis-card callers and tool arguments resolve. Required
// props must be non-empty, enumerated props must belong to their set, and a
// template placeholder the catalog does not declare is an error rather than
// silent empty output.
func Render(name string, props map[string]string) (string, error) {
	component, ok := Spec(name)
	if !ok {
		return "", fmt.Errorf("components: unknown component %q", name)
	}

	values := make(map[string]string, len(component.Params))
	for _, param := range component.Params {
		raw := lookup(props, param.Name)
		if param.Required && strings.TrimSpace(raw) == "" {
			return "", fmt.Errorf("components: %s needs prop %q", component.Name, param.Name)
		}
		if len(param.Values) > 0 && raw != "" {
			if !contains(param.Values, raw) {
				return "", fmt.Errorf("components: %s prop %q must be one of %s, got %q",
					component.Name, param.Name, strings.Join(param.Values, ", "), raw)
			}
		}
		if !param.Markup {
			raw = html.EscapeString(raw)
		}
		values[param.Name] = raw
	}

	raw, err := vault.ReadFile(component.File)
	if err != nil {
		return "", fmt.Errorf("components: read %s: %w", component.File, err)
	}

	out, err := interpolate(string(raw), values)
	if err != nil {
		return "", fmt.Errorf("components: %s: %w", component.Name, err)
	}
	return out, nil
}

// Theme returns the embedded theme document as decoded JSON.
//
// The document is the SSoT the fragments read their density and layout from:
// spacingScale.choice selects a padding set, layout.sidebarWidth is the width
// of the left zone. See docs/usage/THEME_CONFIGURATION.md section 1.
func Theme() (map[string]any, error) {
	raw, err := vault.ReadFile(ThemeFile)
	if err != nil {
		return nil, fmt.Errorf("components: read %s: %w", ThemeFile, err)
	}
	theme := map[string]any{}
	if err := json.Unmarshal(raw, &theme); err != nil {
		return nil, fmt.Errorf("components: parse %s: %w", ThemeFile, err)
	}
	return theme, nil
}

// normalizeName accepts both spellings an agent may send: thesis-card and
// thesis_card name the same component.
func normalizeName(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "_", "-")
}

// lookup reads a prop under its underscore name, then its hyphen spelling.
func lookup(props map[string]string, name string) string {
	if value, ok := props[name]; ok {
		return value
	}
	return props[strings.ReplaceAll(name, "_", "-")]
}

func contains(set []string, value string) bool {
	for _, candidate := range set {
		if candidate == value {
			return true
		}
	}
	return false
}

// interpolate walks a template once, left to right, so a substituted value is
// never reinterpreted as template syntax.
func interpolate(template string, values map[string]string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(template); {
		open := strings.Index(template[i:], "{{")
		if open < 0 {
			out.WriteString(template[i:])
			return out.String(), nil
		}
		open += i
		out.WriteString(template[i:open])

		close := strings.Index(template[open:], "}}")
		if close < 0 {
			return "", fmt.Errorf("unterminated placeholder at byte %d", open)
		}
		close += open
		token := strings.TrimSpace(template[open+2 : close])
		next := close + 2

		switch {
		case strings.HasPrefix(token, "?"):
			name := strings.TrimSpace(token[1:])
			marker := "{{/" + name + "}}"
			blockEnd := strings.Index(template[next:], marker)
			if blockEnd < 0 {
				return "", fmt.Errorf("unclosed block %q", name)
			}
			blockEnd += next
			if strings.TrimSpace(values[name]) != "" {
				inner, err := interpolate(template[next:blockEnd], values)
				if err != nil {
					return "", err
				}
				out.WriteString(inner)
			}
			i = blockEnd + len(marker)
		case strings.HasPrefix(token, "/"):
			return "", fmt.Errorf("unexpected block close %q", token)
		default:
			value, ok := values[token]
			if !ok {
				return "", fmt.Errorf("undeclared placeholder %q", token)
			}
			out.WriteString(value)
			i = next
		}
	}
	return out.String(), nil
}
