// Command portal is the single-binary entry point of Research Portal Studio.
//
// One executable carries four responsibilities: compiling Markdown studies into
// a static portal (build), serving that portal over HTTP (serve), speaking the
// Model Context Protocol to a coding agent over stdio (mcp), and reading or
// writing the portal theme (theme). doctor reports whether the environment can
// do all of them.
package main

import (
	_ "embed"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"text/template"
	"time"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// Version is the reported build version, overridable at link time.
var Version = "0.2.0"

// Exit codes shared by every subcommand.
const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

const usageText = `portal - Research Portal Studio single binary

Usage:
  portal <command> [flags]

Commands:
  build    Compile Markdown studies into a static portal
  serve    Serve a compiled portal over HTTP
  mcp      Run the Model Context Protocol server over stdio
  theme    Inspect or edit the portal theme
  doctor   Report whether this environment can build, serve and serve MCP
  version  Print the binary version
  help     Print this message

Run "portal <command> -h" for the flags of a command.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run dispatches args to a subcommand and returns the process exit code. It is
// the only entry point tests need.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return exitUsage
	}

	command, rest := args[0], args[1:]
	switch command {
	case "build":
		return runBuild(rest, stdout, stderr)
	case "serve":
		return runServe(rest, stdout, stderr)
	case "mcp":
		return runMCP(rest, os.Stdin, stdout, stderr)
	case "theme":
		return runTheme(rest, stdout, stderr)
	case "doctor":
		return runDoctor(rest, stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "portal %s\n", Version)
		return exitOK
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return exitOK
	default:
		fmt.Fprintf(stderr, "portal: unknown command %q\n\n", command)
		fmt.Fprint(stderr, usageText)
		return exitUsage
	}
}

// newFlagSet builds a flag set that writes usage to stderr and never exits the
// process, so every subcommand returns an exit code instead.
func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	return flags
}

// ---------------------------------------------------------------------------
// Theme
// ---------------------------------------------------------------------------

// Typography holds the three font stacks and the base type metrics.
type Typography struct {
	FontSerif    string `json:"fontSerif"`
	FontSans     string `json:"fontSans"`
	FontMono     string `json:"fontMono"`
	BaseFontSize string `json:"baseFontSize"`
	LineHeight   string `json:"lineHeight"`
}

// Layout holds the structural widths and hairline geometry.
type Layout struct {
	MaxWidth       string `json:"maxWidth"`
	SidebarWidth   string `json:"sidebarWidth"`
	InspectorWidth string `json:"inspectorWidth"`
	ContentWidth   string `json:"contentWidth"`
	Radius         string `json:"radius"`
	BorderWidth    string `json:"borderWidth"`
}

// Spacing is one density preset.
type Spacing struct {
	PaddingSection string `json:"paddingSection"`
	PaddingCard    string `json:"paddingCard"`
	GapGrid        string `json:"gapGrid"`
	MarginBlock    string `json:"marginBlock"`
}

// SpacingScale carries the selected preset name and every available preset.
type SpacingScale struct {
	Choice  string             `json:"choice"`
	Options map[string]Spacing `json:"options"`
}

// Theme is the declarative portal.theme.json document.
type Theme struct {
	Theme        string       `json:"theme"`
	Density      string       `json:"density"`
	Typography   Typography   `json:"typography"`
	Layout       Layout       `json:"layout"`
	SpacingScale SpacingScale `json:"spacingScale"`
}

// defaultThemePath is where a project overrides the built-in theme.
const defaultThemePath = "portal.theme.json"

// defaultTheme returns the embedded Monograph defaults. It mirrors
// internal/components/theme.json so the binary carries no data files.
func defaultTheme() Theme {
	return Theme{
		Theme:   "monograph-default",
		Density: "compact",
		Typography: Typography{
			FontSerif:    "Tinos, 'Times New Roman', serif",
			FontSans:     "Arimo, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
			FontMono:     "Cousine, 'SF Mono', Menlo, Consolas, monospace",
			BaseFontSize: "15px",
			LineHeight:   "1.6",
		},
		Layout: Layout{
			MaxWidth:       "1440px",
			SidebarWidth:   "270px",
			InspectorWidth: "320px",
			ContentWidth:   "760px",
			Radius:         "2px",
			BorderWidth:    "1px",
		},
		SpacingScale: SpacingScale{
			Choice: "compact",
			Options: map[string]Spacing{
				"dense": {
					PaddingSection: "1rem",
					PaddingCard:    "0.75rem",
					GapGrid:        "0.5rem",
					MarginBlock:    "0.75rem",
				},
				"compact": {
					PaddingSection: "1.5rem",
					PaddingCard:    "1rem",
					GapGrid:        "1rem",
					MarginBlock:    "1.25rem",
				},
				"comfortable": {
					PaddingSection: "2.5rem",
					PaddingCard:    "1.5rem",
					GapGrid:        "1.5rem",
					MarginBlock:    "2rem",
				},
			},
		},
	}
}

// loadTheme reads path. A missing file is not an error: the built-in theme is
// returned with found set to false.
func loadTheme(path string) (theme Theme, found bool, err error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return defaultTheme(), false, nil
	}
	if err != nil {
		return Theme{}, false, fmt.Errorf("read theme %s: %w", path, err)
	}

	theme = defaultTheme()
	if err := json.Unmarshal(raw, &theme); err != nil {
		return Theme{}, true, fmt.Errorf("parse theme %s: %w", path, err)
	}
	if theme.SpacingScale.Options == nil {
		theme.SpacingScale.Options = defaultTheme().SpacingScale.Options
	}
	if err := theme.Validate(); err != nil {
		return Theme{}, true, fmt.Errorf("invalid theme %s: %w", path, err)
	}
	return theme, true, nil
}

// Validate rejects a theme whose density names no preset or whose fonts are
// empty, the two failures that silently produce an unstyled portal.
func (t Theme) Validate() error {
	if _, ok := t.SpacingScale.Options[t.SpacingScale.Choice]; !ok {
		return fmt.Errorf("spacingScale.choice %q is not one of the defined presets", t.SpacingScale.Choice)
	}
	if t.Density != "" {
		if _, ok := t.SpacingScale.Options[t.Density]; !ok {
			return fmt.Errorf("density %q is not one of the defined presets", t.Density)
		}
	}
	for name, value := range map[string]string{
		"typography.fontSerif": t.Typography.FontSerif,
		"typography.fontSans":  t.Typography.FontSans,
		"typography.fontMono":  t.Typography.FontMono,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is empty", name)
		}
	}
	return nil
}

// ActiveSpacing returns the spacing preset the theme selects.
func (t Theme) ActiveSpacing() Spacing {
	name := t.Density
	if name == "" {
		name = t.SpacingScale.Choice
	}
	if preset, ok := t.SpacingScale.Options[name]; ok {
		return preset
	}
	return defaultTheme().SpacingScale.Options["compact"]
}

// CSS renders the :root token block documented in
// docs/usage/THEME_CONFIGURATION.md section 3.
func (t Theme) CSS() string {
	spacing := t.ActiveSpacing()
	var b strings.Builder
	b.WriteString("@layer reset, tokens, layout, components, editorial;\n\n@layer tokens {\n  :root {\n")
	fmt.Fprintf(&b, "    --font-serif: %s;\n", quoteFontStack(t.Typography.FontSerif))
	fmt.Fprintf(&b, "    --font-sans: %s;\n", quoteFontStack(t.Typography.FontSans))
	fmt.Fprintf(&b, "    --font-mono: %s;\n", quoteFontStack(t.Typography.FontMono))
	fmt.Fprintf(&b, "    --font-size-base: %s;\n", t.Typography.BaseFontSize)
	fmt.Fprintf(&b, "    --line-height: %s;\n", t.Typography.LineHeight)
	b.WriteString("\n")
	fmt.Fprintf(&b, "    --portal-max-w: %s;\n", t.Layout.MaxWidth)
	fmt.Fprintf(&b, "    --sidebar-w: %s;\n", t.Layout.SidebarWidth)
	fmt.Fprintf(&b, "    --inspector-w: %s;\n", t.Layout.InspectorWidth)
	fmt.Fprintf(&b, "    --content-max-w: %s;\n", t.Layout.ContentWidth)
	fmt.Fprintf(&b, "    --radius: %s;\n", t.Layout.Radius)
	fmt.Fprintf(&b, "    --border-w: %s;\n", t.Layout.BorderWidth)
	b.WriteString("\n")
	fmt.Fprintf(&b, "    --padding-section: %s;\n", spacing.PaddingSection)
	fmt.Fprintf(&b, "    --padding-card: %s;\n", spacing.PaddingCard)
	fmt.Fprintf(&b, "    --gap-grid: %s;\n", spacing.GapGrid)
	fmt.Fprintf(&b, "    --margin-block: %s;\n", spacing.MarginBlock)
	b.WriteString("\n    --surface-lowest: #FFFFFF;\n    --surface: #FAFAFA;\n    --surface-high: #E4E4E7;\n    --surface-low: #F4F4F5;\n    --primary: #09090B;\n    --outline-variant: #E4E4E7;\n")
	b.WriteString("  }\n  :root.dark, .dark {\n")
	b.WriteString("    --surface-lowest: #09090B;\n    --surface: #09090B;\n    --surface-high: #27272A;\n    --surface-low: #18181B;\n    --primary: #FAFAFA;\n    --outline-variant: #27272A;\n")
	b.WriteString("  }\n}\n")
	return b.String()
}

// WriteFile persists the theme as indented JSON, creating parent directories.
func (t Theme) WriteFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
		return fmt.Errorf("create theme directory: %w", err)
	}
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return fmt.Errorf("encode theme: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("write theme %s: %w", path, err)
	}
	return nil
}

// genericFonts are the CSS keywords that must stay unquoted in a font stack.
var genericFonts = map[string]bool{
	"serif": true, "sans-serif": true, "monospace": true, "cursive": true,
	"fantasy": true, "system-ui": true, "ui-serif": true, "ui-sans-serif": true,
	"ui-monospace": true, "emoji": true, "math": true, "inherit": true,
}

// quoteFontStack rewrites "Tinos, 'Times New Roman', serif" as
// `"Tinos", "Times New Roman", serif`, the form the token sheet documents.
func quoteFontStack(stack string) string {
	parts := strings.Split(stack, ",")
	for i, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if genericFonts[strings.ToLower(name)] || strings.ContainsAny(name, `"`) {
			parts[i] = name
			continue
		}
		parts[i] = `"` + strings.Trim(name, `'"`) + `"`
	}
	return strings.Join(parts, ", ")
}

// runTheme implements `portal theme get|set|css|init`.
func runTheme(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "portal theme: expected one of get, set, css, init")
		return exitUsage
	}

	sub, rest := args[0], args[1:]
	flags := newFlagSet("theme "+sub, stderr)
	path := flags.String("path", defaultThemePath, "path to portal.theme.json")
	density := flags.String("density", "", "density preset: dense, compact, comfortable")
	fontSerif := flags.String("font-serif", "", "serif font stack")
	fontSans := flags.String("font-sans", "", "sans font stack")
	fontMono := flags.String("font-mono", "", "monospace font stack")
	baseSize := flags.String("base-font-size", "", "base font size, for example 15px")
	lineHeight := flags.String("line-height", "", "base line height, for example 1.6")
	if err := flags.Parse(rest); err != nil {
		return exitUsage
	}

	theme, found, err := loadTheme(*path)
	if err != nil {
		fmt.Fprintf(stderr, "portal theme: %v\n", err)
		return exitFail
	}

	switch sub {
	case "get":
		raw, err := json.MarshalIndent(theme, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "portal theme: %v\n", err)
			return exitFail
		}
		source := *path
		if !found {
			source = *path + " (missing, built-in default)"
		}
		fmt.Fprintf(stdout, "# %s\n%s\n", source, raw)
		return exitOK

	case "css":
		fmt.Fprint(stdout, theme.CSS())
		return exitOK

	case "init":
		if found {
			fmt.Fprintf(stdout, "portal theme: %s already exists, left unchanged\n", *path)
			return exitOK
		}
		if err := theme.WriteFile(*path); err != nil {
			fmt.Fprintf(stderr, "portal theme: %v\n", err)
			return exitFail
		}
		fmt.Fprintf(stdout, "portal theme: wrote %s\n", *path)
		return exitOK

	case "set":
		changed := false
		if *density != "" {
			if _, ok := theme.SpacingScale.Options[*density]; !ok {
				fmt.Fprintf(stderr, "portal theme: unknown density %q (want dense, compact or comfortable)\n", *density)
				return exitUsage
			}
			theme.Density = *density
			theme.SpacingScale.Choice = *density
			changed = true
		}
		if *fontSerif != "" {
			theme.Typography.FontSerif = *fontSerif
			changed = true
		}
		if *fontSans != "" {
			theme.Typography.FontSans = *fontSans
			changed = true
		}
		if *fontMono != "" {
			theme.Typography.FontMono = *fontMono
			changed = true
		}
		if *baseSize != "" {
			theme.Typography.BaseFontSize = *baseSize
			changed = true
		}
		if *lineHeight != "" {
			theme.Typography.LineHeight = *lineHeight
			changed = true
		}
		if !changed {
			fmt.Fprintln(stderr, "portal theme set: no change requested, pass --density or a typography flag")
			return exitUsage
		}
		theme.SpacingScale.Choice = theme.Density
		if err := theme.Validate(); err != nil {
			fmt.Fprintf(stderr, "portal theme: %v\n", err)
			return exitFail
		}
		if err := theme.WriteFile(*path); err != nil {
			fmt.Fprintf(stderr, "portal theme: %v\n", err)
			return exitFail
		}
		fmt.Fprintf(stdout, "portal theme: updated %s (density %s)\n", *path, theme.Density)
		return exitOK

	default:
		fmt.Fprintf(stderr, "portal theme: unknown subcommand %q (want get, set, css, init)\n", sub)
		return exitUsage
	}
}

// ---------------------------------------------------------------------------
// build
// ---------------------------------------------------------------------------

// buildOptions are the resolved flags of `portal build`.
type buildOptions struct {
	Source    string
	Output    string
	Config    string
	ThemePath string
	Quiet     bool
}

// doc is one discovered Markdown source and its compiled target.
type headingItem struct {
	Level  int
	Title  string
	Anchor string
}

type doc struct {
	SourcePath  string
	Target      string
	Title       string
	Category    string
	Subcategory string
	Body        string
	IsIndex     bool
	Headings    []headingItem
	Meta        map[string]string
}

// runBuild implements `portal build`.
func runBuild(args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("build", stderr)
	source := flags.String("source", ".", "root directory of the Markdown repository")
	flags.StringVar(source, "s", ".", "shorthand for --source")
	output := flags.String("output", "./portal", "directory that receives the compiled portal")
	flags.StringVar(output, "o", "./portal", "shorthand for --output")
	config := flags.String("config", "portal.yaml", "portal.yaml navigation file")
	flags.StringVar(config, "c", "portal.yaml", "shorthand for --config")
	themePath := flags.String("theme", defaultThemePath, "portal.theme.json to compile against")
	quiet := flags.Bool("quiet", false, "print only errors")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: portal build [flags]\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}

	opts := buildOptions{Source: *source, Output: *output, Config: *config, ThemePath: *themePath, Quiet: *quiet}
	pages, err := compileSite(opts, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "portal build: %v\n", err)
		return exitFail
	}
	if !opts.Quiet {
		fmt.Fprintf(stdout, "portal build: %d page(s) written to %s\n", pages, opts.Output)
	}
	return exitOK
}

// compileSite walks the source tree, renders every Markdown file and writes the
// portal. It returns the number of pages written.
func compileSite(opts buildOptions, stderr io.Writer) (int, error) {
	source, err := filepath.Abs(opts.Source)
	if err != nil {
		return 0, err
	}
	if info, err := os.Stat(source); err != nil || !info.IsDir() {
		return 0, fmt.Errorf("source %s is not a directory", opts.Source)
	}

	theme, _, err := loadTheme(opts.ThemePath)
	if err != nil {
		return 0, err
	}

	if _, err := os.Stat(opts.Config); err == nil {
		fmt.Fprintf(stderr, "portal build: navigation from %s is not implemented yet, using discovery mode\n", opts.Config)
	}

	renderer := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(gmhtml.WithUnsafe()),
	)

	var sources []string
	cfgPath := filepath.Join(opts.Source, opts.Config)
	if _, err := os.Stat(cfgPath); err == nil {
		if pcfg, err := parsePortalYAML(cfgPath); err == nil && len(pcfg.Studies) > 0 {
			for _, study := range pcfg.Studies {
				targetPath := filepath.Join(opts.Source, study)
				if _, sErr := os.Stat(targetPath); sErr == nil {
					sources = append(sources, targetPath)
				}
			}
		}
	}
	if len(sources) == 0 {
		var err error
		sources, err = discoverMarkdown(source, opts.Output)
		if err != nil {
			return 0, err
		}
	}
	if len(sources) == 0 {
		return 0, fmt.Errorf("no Markdown files found under %s", opts.Source)
	}

	docs := make([]doc, 0, len(sources))
	for _, path := range sources {
		raw, err := os.ReadFile(path)
		if err != nil {
			return 0, fmt.Errorf("read %s: %w", path, err)
		}
		body, title, meta := splitFrontmatterWithMeta(string(raw))
		if title == "" {
			title = headingTitle(body)
		}
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}

		headings := extractHeadings(body)

		var rendered strings.Builder
		if err := renderer.Convert([]byte(body), &rendered); err != nil {
			return 0, fmt.Errorf("render %s: %w", path, err)
		}

		rel, err := filepath.Rel(source, path)
		if err != nil {
			return 0, err
		}
		target := targetName(rel)

		// Determine Category & Subcategory / Track
		category := "General"
		subcategory := ""
		relParts := strings.Split(filepath.ToSlash(rel), "/")
		if len(relParts) > 1 {
			category = relParts[0]
			category = strings.ReplaceAll(category, "_", " ")
			// If file is nested deeper (e.g. A_RESOURCE_UTILIZATION/A_1_SYSTEM_COMPONENTS/file.md)
			if len(relParts) > 2 {
				subcategory = strings.ReplaceAll(relParts[1], "_", " ")
			}
		}
		if c, ok := meta["category"]; ok && c != "" {
			category = c
		} else if k, ok := meta["kicker"]; ok && k != "" {
			category = k
		}
		if sub, ok := meta["subcategory"]; ok && sub != "" {
			subcategory = sub
		}
		// If subcategory equals category or is empty, leave empty
		if strings.EqualFold(category, subcategory) {
			subcategory = ""
		}

		docs = append(docs, doc{
			SourcePath:  path,
			Target:      target,
			Title:       title,
			Category:    category,
			Subcategory: subcategory,
			Body:        wrapTables(normalizeLinks(rendered.String())),
			IsIndex:     target == "index.html",
			Headings:    headings,
			Meta:        meta,
		})
	}

	// README first so the sidebar opens on the executive summary.
	sort.SliceStable(docs, func(i, j int) bool {
		if docs[i].IsIndex != docs[j].IsIndex {
			return docs[i].IsIndex
		}
		return docs[i].Title < docs[j].Title
	})

	if err := os.MkdirAll(opts.Output, 0o755); err != nil {
		return 0, fmt.Errorf("create output %s: %w", opts.Output, err)
	}

	shell, err := template.New("shell").Parse(shellTemplate)
	if err != nil {
		return 0, err
	}
	themeCSS := theme.CSS()

	for idx, page := range docs {
		body := page.Body
		// Inject section stepper if there are multiple documents
		if len(docs) > 1 {
			var prevDoc, nextDoc *doc
			if idx > 0 {
				prevDoc = &docs[idx-1]
			}
			if idx+1 < len(docs) {
				nextDoc = &docs[idx+1]
			}
			body += renderStepper(prevDoc, nextDoc)
		}
		kicker := page.Category
		if k, ok := page.Meta["kicker"]; ok && k != "" {
			kicker = k
		}
		targetDir := filepath.Dir(page.Target)
		assetRoot := ""
		if targetDir != "." && targetDir != "/" {
			depth := len(strings.Split(filepath.ToSlash(targetDir), "/"))
			assetRoot = strings.Repeat("../", depth)
		}

		payload := shellData{
			Title:       page.Title,
			SiteTitle:   "Research Portal Studio",
			BrandTag:    "RESEARCH",
			Density:     theme.Density,
			Nav:         buildNavWithRoot(docs, &page, assetRoot),
			Inspector:   buildInspector(page),
			Body:        body,
			ThemeCSS:    themeCSS,
			BaseCSS:     baseCSS,
			Active:      page.Target,
			Kicker:      kicker,
			HasHeadings: len(page.Headings) > 0,
			AssetRoot:   assetRoot,
		}
		path := filepath.Join(opts.Output, page.Target)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return 0, fmt.Errorf("create page directory: %w", err)
		}
		file, err := os.Create(path)
		if err != nil {
			return 0, fmt.Errorf("create %s: %w", path, err)
		}
		if err := shell.Execute(file, payload); err != nil {
			file.Close()
			return 0, fmt.Errorf("write %s: %w", path, err)
		}
		if err := file.Close(); err != nil {
			return 0, fmt.Errorf("close %s: %w", path, err)
		}
	}

	if err := os.WriteFile(filepath.Join(opts.Output, "theme.css"), []byte(themeCSS), 0o644); err != nil {
		return 0, fmt.Errorf("write theme.css: %w", err)
	}
	for _, asset := range []string{"app.js"} {
		if err := copyAsset(filepath.Join(opts.Source, asset), filepath.Join(opts.Output, asset)); err != nil {
			return 0, err
		}
	}
	// Write embedded Monograph style.css, unless source explicitly has its own style.css
	sourceStyle := filepath.Join(opts.Source, "style.css")
	if _, err := os.Stat(sourceStyle); err == nil {
		if err := copyAsset(sourceStyle, filepath.Join(opts.Output, "style.css")); err != nil {
			return 0, err
		}
	} else {
		if err := os.WriteFile(filepath.Join(opts.Output, "style.css"), []byte(defaultStyleCSS), 0644); err != nil {
			return 0, fmt.Errorf("write default style.css: %w", err)
		}
	}
	return len(docs), nil
}

// copyAsset copies an optional asset, ignoring a source that does not exist.
func copyAsset(from, to string) error {
	raw, err := os.ReadFile(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read asset %s: %w", from, err)
	}
	if err := os.WriteFile(to, raw, 0o644); err != nil {
		return fmt.Errorf("write asset %s: %w", to, err)
	}
	return nil
}

// PortalConfig models the optional portal.yaml study manifest.
type PortalConfig struct {
	Title   string   `json:"title"`
	Studies []string `json:"studies"`
}

func parsePortalYAML(path string) (*PortalConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &PortalConfig{}
	lines := strings.Split(string(raw), "\n")
	inStudies := false
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "title:") {
			cfg.Title = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "title:")), `"'`)
		} else if strings.HasPrefix(trimmed, "studies:") {
			inStudies = true
		} else if inStudies {
			if strings.HasPrefix(trimmed, "- ") {
				item := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), `"'`)
				cfg.Studies = append(cfg.Studies, item)
			} else if strings.HasSuffix(trimmed, ":") {
				inStudies = false
			}
		}
	}
	return cfg, nil
}

// discoverMarkdown returns every Markdown file under root, skipping version
// control, dependency and output directories.
func discoverMarkdown(root, output string) ([]string, error) {
	skip := map[string]bool{".git": true, "node_modules": true, ".scratch": true, "archive": true}
	absOutput, _ := filepath.Abs(output)

	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skip[entry.Name()] {
				return fs.SkipDir
			}
			if abs, err := filepath.Abs(path); err == nil && abs == absOutput {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".md") {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	sort.Strings(found)
	return found, nil
}

// splitFrontmatter strips a leading YAML block and returns the remaining body
// with a title taken from the frontmatter, if it names one.
func splitFrontmatter(raw string) (body, title string) {
	trimmed := strings.TrimPrefix(raw, "\ufeff")
	if !strings.HasPrefix(trimmed, "---\n") && !strings.HasPrefix(trimmed, "---\r\n") {
		return trimmed, ""
	}
	rest := trimmed[strings.Index(trimmed, "\n")+1:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return trimmed, ""
	}
	header := rest[:end]
	body = rest[end+len("\n---"):]
	body = strings.TrimPrefix(body, "\r")
	body = strings.TrimPrefix(body, "\n")
	for _, line := range strings.Split(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "title") {
			title = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return body, title
}

// headingTitle returns the text of the first level-one heading.

// extractHeadings collects H2 headings from Markdown body for the On This Page TOC.
func extractHeadings(rawBody string) []headingItem {
	var items []headingItem
	inCodeBlock := false
	for _, line := range strings.Split(rawBody, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
			continue
		}
		if inCodeBlock {
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			if title != "" {
				anchor := slugify(title)
				items = append(items, headingItem{Level: 2, Title: title, Anchor: anchor})
			}
		}
	}
	return items
}

// splitFrontmatterWithMeta returns body, title, and all key-value pairs.
func splitFrontmatterWithMeta(raw string) (body, title string, meta map[string]string) {
	meta = make(map[string]string)
	trimmed := strings.TrimPrefix(raw, "\ufeff")
	if !strings.HasPrefix(trimmed, "---\n") && !strings.HasPrefix(trimmed, "---\r\n") {
		return trimmed, "", meta
	}
	rest := trimmed[strings.Index(trimmed, "\n")+1:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return trimmed, "", meta
	}
	header := rest[:end]
	body = rest[end+len("\n---"):]
	body = strings.TrimPrefix(body, "\r")
	body = strings.TrimPrefix(body, "\n")
	for _, line := range strings.Split(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k := strings.TrimSpace(key)
		v := strings.Trim(strings.TrimSpace(value), `"'`)
		meta[k] = v
		if strings.EqualFold(k, "title") {
			title = v
		}
	}
	return body, title, meta
}

func headingTitle(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

// slugify lowercases a page name and reduces it to URL-safe characters.
func slugify(name string) string {
	var b strings.Builder
	previousDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			previousDash = false
		case !previousDash:
			b.WriteRune('-')
			previousDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "page"
	}
	return slug
}

// targetName maps a source path to its compiled HTML filename. README.md is the
// site index, everything else keeps its directory and takes a slugged name.
func targetName(rel string) string {
	dir := filepath.Dir(rel)
	base := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	var name string
	if strings.EqualFold(base, "readme") || strings.EqualFold(base, "index") {
		name = "index.html"
	} else {
		name = slugify(base) + ".html"
	}
	if dir == "." {
		return name
	}
	return filepath.ToSlash(filepath.Join(dir, name))
}


var tableRegex = regexp.MustCompile(`(?s)(<table\b[^>]*>.*?</table>)`)

// wrapTables isolates markdown tables in an auto-scrolling container.
func wrapTables(html string) string {
	return tableRegex.ReplaceAllString(html, `<div class="table-wrap overflow-x-auto my-4 border border-light-outline-variant dark:border-dark-outline-variant rounded">$1</div>`)
}

var markdownHref = regexp.MustCompile(`href="([^"]+?)\.md(#[^"]*)?"`)

// normalizeLinks rewrites intra-corpus .md links to their compiled .html
// targets, preserving anchors, as docs/dev/ARCHITECTURE.md stage 3 requires.
func normalizeLinks(rendered string) string {
	return markdownHref.ReplaceAllStringFunc(rendered, func(match string) string {
		sub := markdownHref.FindStringSubmatch(match)
		href := sub[1]
		if strings.HasSuffix(href, "README") || strings.HasSuffix(href, "readme") {
			href = strings.TrimSuffix(href, "README")
			href = strings.TrimSuffix(href, "readme") + "index"
		}
		return `href="` + href + `.html` + sub[2] + `"`
	})
}

// shellData feeds shellTemplate.
type shellData struct {
	Title       string
	SiteTitle   string
	BrandTag    string
	Density     string
	Nav         string
	Inspector   string
	Body        string
	ThemeCSS    string
	BaseCSS     string
	Active      string
	Kicker      string
	HasHeadings bool
	AssetRoot   string
}

// buildNav renders the sidebar link list with the current page marked.

// renderStepper generates the sequential next/previous footer for studies.
func renderStepper(prev, next *doc) string {
	if prev == nil && next == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(`
<nav aria-label="Section navigation" class="w-full mt-8 pt-6 border-t border-light-outline-variant dark:border-dark-outline-variant grid grid-cols-1 sm:grid-cols-2 gap-gutter-md">`)
	if prev != nil {
		fmt.Fprintf(&b, `<a href="%s" class="border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low hover:bg-light-surface-container-low dark:hover:bg-dark-surface-container rounded p-gutter-md text-left transition-colors"><header class="mb-gutter-xs"><span class="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-outline">← Previous Section</span></header><div><p class="font-title text-title-md text-light-on-surface dark:text-dark-on-surface">%s</p></div></a>`,
			prev.Target, template.HTMLEscapeString(prev.Title))
	} else {
		b.WriteString(`<div></div>`)
	}
	if next != nil {
		fmt.Fprintf(&b, `<a href="%s" class="border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low hover:bg-light-surface-container-low dark:hover:bg-dark-surface-container rounded p-gutter-md text-right transition-colors"><header class="mb-gutter-xs"><span class="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-outline">Next Section →</span></header><div><p class="font-title text-title-md text-light-on-surface dark:text-dark-on-surface">%s</p></div></a>`,
			next.Target, template.HTMLEscapeString(next.Title))
	}
	b.WriteString(`</nav>
`)
	return b.String()
}


// buildNav generates the 4-tier Monograph left navigation rail.
func buildNav(docs []doc, current *doc) string {
	return buildNavWithRoot(docs, current, "")
}

func buildNavWithRoot(docs []doc, current *doc, root string) string {
	var b strings.Builder

	// Clean single nav list
	b.WriteString(`<nav aria-label="Portal Navigation" class="flex flex-col gap-gutter-md">`)

	// Overview entry
	b.WriteString(`<section><ul class="nav-list">`)
	for _, d := range docs {
		if d.IsIndex {
			activeClass := "text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container dark:hover:bg-dark-surface-container"
			activeAttr := ""
			if current != nil && current.Target == d.Target {
				activeAttr = ` class="is-active"`
				activeClass = "bg-light-surface-container-high dark:bg-dark-surface-container-high font-semibold text-light-on-surface dark:text-dark-on-surface border-l-2 border-l-light-primary dark:border-l-dark-primary"
			}
			linkHref := root + d.Target
			escapedTitle := template.HTMLEscapeString(d.Title)
			fmt.Fprintf(&b, `<li><a href="%s"%s title="%s" class="block px-3 py-1.5 rounded text-[14px] font-body transition-colors truncate %s">%s</a></li>`,
				linkHref, activeAttr, escapedTitle, activeClass, escapedTitle)
		}
	}
	b.WriteString(`</ul></section>`)

	// Grouped Studies by Category and Subcategory
	categories := make(map[string][]doc)
	var catOrder []string
	for _, d := range docs {
		if d.IsIndex {
			continue
		}
		cat := d.Category
		if len(categories[cat]) == 0 {
			catOrder = append(catOrder, cat)
		}
		categories[cat] = append(categories[cat], d)
	}
	sort.Strings(catOrder)

	for _, cat := range catOrder {
		catDocs := categories[cat]
		hasActive := false
		for _, d := range catDocs {
			if current != nil && current.Target == d.Target {
				hasActive = true
				break
			}
		}
		openAttr := ""
		if hasActive {
			openAttr = " open"
		}

		fmt.Fprintf(&b, `<details class="nav-group flex flex-col gap-1"%s>`, openAttr)
		fmt.Fprintf(&b, `<summary class="flex items-center justify-between cursor-pointer px-2 py-1 rounded select-none text-light-on-surface dark:text-dark-on-surface hover:bg-light-surface-container dark:hover:bg-dark-surface-container transition-colors group">`)
		fmt.Fprintf(&b, `<span class="font-body text-[14px] uppercase tracking-wider font-bold">%s</span>`, template.HTMLEscapeString(cat))
		b.WriteString(`<svg class="nav-chevron w-3.5 h-3.5 opacity-60 group-hover:opacity-100 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"></polyline></svg>`)
		b.WriteString(`</summary>`)

		// Group into subcategories or root items
		subgroups := make(map[string][]doc)
		var subOrder []string
		for _, d := range catDocs {
			sub := d.Subcategory
			if len(subgroups[sub]) == 0 {
				subOrder = append(subOrder, sub)
			}
			subgroups[sub] = append(subgroups[sub], d)
		}
		sort.Strings(subOrder)

		b.WriteString(`<div class="flex flex-col gap-1 mt-0.5 pl-3 border-l border-light-outline-variant/60 dark:border-dark-outline-variant/60 ml-2">`)
		for _, sub := range subOrder {
			sDocs := subgroups[sub]
			sort.Slice(sDocs, func(i, j int) bool {
				return strings.ToLower(sDocs[i].Title) < strings.ToLower(sDocs[j].Title)
			})

			if sub == "" {
				// Direct items
				b.WriteString(`<ul class="flex flex-col gap-0.5">`)
				for _, d := range sDocs {
					activeClass := "text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container dark:hover:bg-dark-surface-container"
					activeAttr := ""
					if current != nil && current.Target == d.Target {
						activeAttr = ` class="is-active"`
						activeClass = "bg-light-surface-container-high dark:bg-dark-surface-container-high font-semibold text-light-on-surface dark:text-dark-on-surface border-l-2 border-l-light-primary dark:border-l-dark-primary"
					}
					linkHref := root + d.Target
					escapedTitle := template.HTMLEscapeString(d.Title)
					fmt.Fprintf(&b, `<li><a href="%s"%s title="%s" class="block px-2 py-1 rounded text-[14px] font-body transition-colors truncate %s">%s</a></li>`,
						linkHref, activeAttr, escapedTitle, activeClass, escapedTitle)
				}
				b.WriteString(`</ul>`)
			} else {
				// Subgroup with its own micro-chevron
				subActive := false
				for _, d := range sDocs {
					if current != nil && current.Target == d.Target {
						subActive = true
						break
					}
				}
				subOpen := ""
				if subActive {
					subOpen = " open"
				}
				fmt.Fprintf(&b, `<details class="nav-subgroup flex flex-col gap-0.5"%s>`, subOpen)
				fmt.Fprintf(&b, `<summary class="flex items-center justify-between cursor-pointer px-2 py-0.5 rounded select-none text-light-on-surface dark:text-dark-on-surface hover:bg-light-surface-container/60 dark:hover:bg-dark-surface-container/60 transition-colors group">`)
				fmt.Fprintf(&b, `<span class="font-body text-[14px] uppercase tracking-wide font-medium">%s</span>`, template.HTMLEscapeString(sub))
				b.WriteString(`<svg class="nav-subchevron w-3 h-3 opacity-50 group-hover:opacity-90 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"></polyline></svg>`)
				b.WriteString(`</summary>`)
				b.WriteString(`<ul class="flex flex-col gap-0.5 mt-0.5 pl-3 border-l border-light-outline-variant/40 dark:border-dark-outline-variant/40 ml-2">`)
				for _, d := range sDocs {
					activeClass := "text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container dark:hover:bg-dark-surface-container"
					activeAttr := ""
					if current != nil && current.Target == d.Target {
						activeAttr = ` class="is-active"`
						activeClass = "bg-light-surface-container-high dark:bg-dark-surface-container-high font-semibold text-light-on-surface dark:text-dark-on-surface border-l-2 border-l-light-primary dark:border-l-dark-primary"
					}
					linkHref := root + d.Target
					escapedTitle := template.HTMLEscapeString(d.Title)
					fmt.Fprintf(&b, `<li><a href="%s"%s title="%s" class="block px-2 py-1 rounded text-[14px] font-body transition-colors truncate %s">%s</a></li>`,
						linkHref, activeAttr, escapedTitle, activeClass, escapedTitle)
				}
				b.WriteString(`</ul></details>`)
			}
		}
		b.WriteString(`</div></details>`)
	}

	b.WriteString(`</nav>`)
	return b.String()
}
// buildInspector synthesizes Zone 3 (Right Inspector Rail) from document metadata.
func buildInspector(d doc) string {
	var b strings.Builder
	b.WriteString(`<section class="flex flex-col gap-gutter-md">`)
	b.WriteString(`<h2 class="font-mono text-mono-sm uppercase tracking-wider text-light-on-surface-variant dark:text-dark-outline px-gutter-xs">Artifact Inspector</h2>`)
	
	b.WriteString(`<div class="border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low rounded p-gutter-md flex flex-col gap-gutter-sm text-body-md">`)
	fmt.Fprintf(&b, `<div class="flex flex-col"><span class="font-mono text-[11px] text-light-on-surface-variant dark:text-dark-outline uppercase">Document</span><span class="font-medium text-light-on-surface dark:text-dark-on-surface truncate">%s</span></div>`, template.HTMLEscapeString(d.Title))
	fmt.Fprintf(&b, `<div class="flex flex-col"><span class="font-mono text-[11px] text-light-on-surface-variant dark:text-dark-outline uppercase">Track</span><span class="text-light-on-surface dark:text-dark-on-surface">%s</span></div>`, template.HTMLEscapeString(d.Category))
	
	status := "Published"
	if s, ok := d.Meta["status"]; ok && s != "" {
		status = s
	}
	fmt.Fprintf(&b, `<div class="flex items-center justify-between"><span class="font-mono text-[11px] text-light-on-surface-variant dark:text-dark-outline uppercase">Status</span><span class="font-mono text-label-sm font-semibold px-1.5 py-0.5 rounded bg-light-surface-container dark:bg-dark-surface-container text-light-on-surface dark:text-dark-on-surface">%s</span></div>`, template.HTMLEscapeString(status))
	
	if author, ok := d.Meta["author"]; ok && author != "" {
		fmt.Fprintf(&b, `<div class="flex flex-col"><span class="font-mono text-[11px] text-light-on-surface-variant dark:text-dark-outline uppercase">Author</span><span class="text-light-on-surface dark:text-dark-on-surface">%s</span></div>`, template.HTMLEscapeString(author))
	}
	if model, ok := d.Meta["model"]; ok && model != "" {
		fmt.Fprintf(&b, `<div class="flex flex-col"><span class="font-mono text-[11px] text-light-on-surface-variant dark:text-dark-outline uppercase">Target Model</span><span class="font-mono text-label-sm text-light-on-surface dark:text-dark-on-surface">%s</span></div>`, template.HTMLEscapeString(model))
	}
	b.WriteString(`</div>`)

	b.WriteString(`<div class="border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low rounded p-gutter-md flex flex-col gap-gutter-xs font-mono text-[11px] text-light-on-surface-variant dark:text-dark-outline">`)
	b.WriteString(`<span>REPRODUCIBILITY CONTRACT</span>`)
	b.WriteString(`<span class="text-light-on-surface dark:text-dark-on-surface">● Deterministic Build</span>`)
	b.WriteString(`<span>Runtime: Single Binary</span>`)
	b.WriteString(`</div>`)

	b.WriteString(`</section>`)
	return b.String()
}

const shellTemplate = `<!doctype html>
<html lang="en" class="light" data-density="{{.Density}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} - {{.SiteTitle}}</title>
<link rel="stylesheet" href="{{.AssetRoot}}style.css">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Arimo:wght@400;500;600;700&family=Cousine:wght@400;700&family=Tinos:wght@400;700&display=swap" rel="stylesheet">
<link href="https://fonts.googleapis.com/css2?family=Material+Symbols+Outlined:wght,FILL@100..700,0..1&display=block" rel="stylesheet">
<style>
{{.ThemeCSS}}
.material-symbols-outlined {
  display: inline-block;
  width: 1em;
  height: 1em;
  line-height: 1 !important;
  box-sizing: content-box;
  overflow: hidden;
  white-space: nowrap;
  direction: ltr;
  vertical-align: middle;
}
</style>
</head>
<body class="bg-light-background dark:bg-dark-background text-light-on-background dark:text-dark-on-background font-body antialiased selection:bg-light-primary selection:text-light-on-primary dark:selection:bg-dark-primary dark:selection:text-dark-on-primary min-h-screen flex flex-col">

  <!-- MOBILE TOP BAR (lg:hidden) -->
  <header class="lg:hidden sticky top-0 z-30 h-11 border-b border-light-outline-variant dark:border-dark-outline-variant bg-light-surface dark:bg-dark-surface px-gutter-md flex items-center justify-between gap-gutter-md shrink-0">
    <div class="flex items-center gap-gutter-md min-w-0">
      <button id="sidebar-toggle" type="button" aria-label="Toggle navigation rail" class="inline-flex items-center justify-center w-8 h-8 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low text-light-on-surface dark:text-dark-on-surface hover:bg-light-surface-container-low dark:hover:bg-dark-surface-container transition-colors shrink-0">
        <span class="material-symbols-outlined text-[18px]">menu</span>
      </button>
      <span class="truncate font-semibold text-label-lg text-light-on-surface dark:text-dark-on-surface">{{.SiteTitle}}</span>
    </div>
    <div class="flex items-center gap-gutter-xs">
      <button id="mobile-cmdk-trigger" type="button" class="inline-flex items-center justify-center w-8 h-8 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low text-light-on-surface dark:text-dark-on-surface">
        <span class="material-symbols-outlined text-[16px]">search</span>
      </button>
      <button id="mobile-theme-toggle" type="button" aria-label="Toggle theme" class="inline-flex items-center justify-center w-8 h-8 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low text-light-on-surface dark:text-dark-on-surface">
        <span class="material-symbols-outlined text-[16px]">dark_mode</span>
      </button>
    </div>
  </header>

  <!-- Backdrop for Mobile Navigation Drawer -->
  <div id="sidebar-backdrop" class="hidden fixed inset-0 z-30 bg-black/40 backdrop-blur-sm lg:hidden"></div>

  <!-- 3-ZONE BODY SHELL -->
  <div class="flex-1 flex items-start">

    <!-- LEFT RAIL (270px design token, sticky viewport bound) -->
    <aside id="left-rail" aria-label="Navigation" class="hidden lg:flex flex-col w-[270px] min-w-[270px] max-w-[270px] shrink-0 border-r border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container-low p-gutter-md gap-gutter-md sticky top-0 h-screen overflow-y-auto">
      
      <!-- TOP CONTROLS: Brand, Breadcrumb & Theme Toggle -->
      <div class="flex flex-col gap-2.5 pb-2 border-b border-light-outline-variant/80 dark:border-dark-outline-variant/80 shrink-0">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2 min-w-0">
            <span class="inline-block w-2.5 h-2.5 rounded-full bg-light-primary dark:bg-dark-primary shrink-0"></span>
            <span class="font-bold text-[15px] text-light-on-surface dark:text-dark-on-surface truncate">{{.SiteTitle}}</span>
          </div>
          <button id="theme-toggle" type="button" aria-label="Toggle theme" class="inline-flex items-center justify-center w-7 h-7 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low text-light-on-surface dark:text-dark-on-surface hover:bg-light-surface-container-low dark:hover:bg-dark-surface-container transition-colors shrink-0">
            <span class="material-symbols-outlined text-[15px]">dark_mode</span>
          </button>
        </div>

        <!-- SEARCH BUTTON (CMDK) -->
        <button id="cmdk-trigger" type="button" class="w-full flex items-center justify-between px-2.5 py-1.5 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-on-surface dark:hover:text-dark-on-surface hover:bg-light-surface-container-low dark:hover:bg-dark-surface-container transition-colors shadow-sm">
          <div class="flex items-center gap-2">
            <span class="material-symbols-outlined text-[15px]">search</span>
            <span class="font-label text-[13px]">Search studies...</span>
          </div>
          <kbd class="font-mono text-[11px] px-1.5 py-0.5 rounded bg-light-surface-container dark:bg-dark-surface-container border border-light-outline-variant dark:border-dark-outline-variant text-light-on-surface-variant dark:text-dark-outline">⌘K</kbd>
        </button>
      </div>

      {{.Nav}}

      <footer class="mt-auto pt-gutter-md border-t border-light-outline-variant dark:border-dark-outline-variant font-mono text-[11px] text-light-on-surface-variant dark:text-dark-outline flex items-center gap-gutter-xs">
        <span class="inline-block w-1.5 h-1.5 rounded-full bg-light-primary dark:bg-dark-primary"></span>
        <span>{{.BrandTag}}</span>
      </footer>
    </aside>

    <!-- MAIN READING STAGE (natural page scroll) -->
    <main class="flex-1 min-w-0 px-gutter-xl py-gutter-lg">
      <div class="max-w-[1200px] mx-auto flex flex-col gap-6">
        <header class="w-full flex flex-col gap-gutter-xs border-b border-light-outline-variant dark:border-dark-outline-variant pb-gutter-md">
          <nav aria-label="Breadcrumb" class="flex items-center gap-1.5 font-mono text-[12px] text-light-on-surface-variant dark:text-dark-outline">
            <span>{{.SiteTitle}}</span>
            <span>/</span>
            <span class="uppercase tracking-wider">{{.Kicker}}</span>
          </nav>
          <h1 class="font-headline text-display-lg text-light-on-surface dark:text-dark-on-surface">
            {{.Title}}
          </h1>
        </header>

        <article class="markdown-body w-full flex flex-col gap-gutter-sm text-light-on-surface dark:text-dark-on-surface">
          {{.Body}}
        </article>
      </div>
    </main>

    <!-- RIGHT RAIL: INSPECTOR (320px design token, sticky viewport bound) -->
    <aside id="right-rail" aria-label="Study Inspector" class="hidden xl:flex flex-col w-[320px] min-w-[320px] max-w-[320px] shrink-0 border-l border-light-outline-variant dark:border-dark-outline-variant bg-light-surface dark:bg-dark-surface p-gutter-md gap-gutter-lg sticky top-0 h-screen overflow-y-auto">
      {{.Inspector}}
    </aside>

  </div>

  <script>
    const setupTheme = (id) => {
      const btn = document.getElementById(id);
      if (btn) {
        btn.addEventListener("click", () => {
          document.documentElement.classList.toggle("dark");
        });
      }
    };
    setupTheme("theme-toggle");
    setupTheme("mobile-theme-toggle");

    const setupCmdk = (id) => {
      const btn = document.getElementById(id);
      if (btn) {
        btn.addEventListener("click", () => {
          // If CMDK dialog exists, trigger it; otherwise focus/noop
          const cmdkDialog = document.getElementById("cmdk-dialog");
          if (cmdkDialog) cmdkDialog.showModal();
        });
      }
    };
    setupCmdk("cmdk-trigger");
    setupCmdk("mobile-cmdk-trigger");

    const railBtn = document.getElementById("sidebar-toggle");
    const rail = document.getElementById("left-rail");
    const backdrop = document.getElementById("sidebar-backdrop");
    if (railBtn && rail) {
      railBtn.addEventListener("click", () => {
        const isHidden = rail.classList.contains("hidden");
        if (isHidden) {
          rail.classList.remove("hidden");
          rail.classList.add("fixed", "inset-y-0", "left-0", "z-40", "shadow-xl");
          if (backdrop) backdrop.classList.remove("hidden");
        } else {
          rail.classList.add("hidden");
          rail.classList.remove("fixed", "inset-y-0", "left-0", "z-40", "shadow-xl");
          if (backdrop) backdrop.classList.add("hidden");
        }
      });
    }
    if (backdrop) {
      backdrop.addEventListener("click", () => {
        rail.classList.add("hidden");
        rail.classList.remove("fixed", "inset-y-0", "left-0", "z-40", "shadow-xl");
        backdrop.classList.add("hidden");
      });
    }
  </script>
</body>
</html>
`

const baseCSS = `@layer layout, components, editorial;

@layer layout {
  body {
    margin: 0;
    background: var(--surface);
    color: var(--primary);
    font-family: var(--font-sans);
    font-size: var(--font-size-base);
    line-height: var(--line-height);
  }
  .portal-shell {
    display: grid;
    grid-template-columns: var(--sidebar-w) minmax(0, 1fr);
    max-width: var(--portal-max-w);
    margin: 0 auto;
    min-height: 100vh;
  }
  .portal-sidebar {
    border-right: var(--border-w) solid var(--outline-variant);
    padding: var(--padding-section);
    display: flex;
    flex-direction: column;
    gap: var(--gap-grid);
  }
  .portal-main { padding: var(--padding-section); }
}

@layer components {
  .brand-tag {
    font-family: var(--font-mono);
    letter-spacing: 0.14em;
    font-size: 0.7rem;
    text-transform: uppercase;
  }
  .nav-list { list-style: none; margin: 0; padding: 0; }
  .nav-list a {
    display: block;
    padding: 0.35rem 0.5rem;
    color: inherit;
    text-decoration: none;
    border-left: 2px solid transparent;
  }
  .nav-list a.is-active { border-left-color: var(--primary); font-weight: 600; }
  .sidebar-footer {
    margin-top: auto;
    font-family: var(--font-mono);
    font-size: 0.7rem;
    color: var(--surface-high);
    display: flex;
    align-items: center;
    gap: 0.4rem;
  }
  .status-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--primary);
  }
  .study-card {
    max-width: var(--content-max-w);
    background: var(--surface-lowest);
    border: var(--border-w) solid var(--outline-variant);
    border-radius: var(--radius);
    padding: var(--padding-card);
    margin-block: var(--margin-block);
  }
  .table-wrap { overflow-x: auto; }
  table { border-collapse: collapse; width: 100%; }
  th, td { border-bottom: var(--border-w) solid var(--outline-variant); padding: 0.5rem 0.75rem; text-align: left; }
  pre { overflow-x: auto; font-family: var(--font-mono); }
}

@layer editorial {
  h1, h2, h3, h4 { font-family: var(--font-serif); line-height: 1.25; }
  h1 { font-size: 2rem; margin-block: 0 1rem; }
  h2 { font-size: 1.35rem; margin-block: var(--margin-block) 0.5rem; }
  a { color: var(--primary); text-underline-offset: 2px; }
  blockquote {
    margin-inline: 0;
    padding-left: var(--padding-card);
    border-left: 2px solid var(--primary);
  }
}
`

// ---------------------------------------------------------------------------
// serve
// ---------------------------------------------------------------------------

// notFoundHTML is a self-contained styled page for paths the compiled portal
// does not contain. Inline style keeps it renderable without any site asset.
const notFoundHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>404 · Research Portal Studio</title>
<style>
  :root { color-scheme: light dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    min-height: 100vh;
    display: grid;
    place-items: center;
    background: #fafafa;
    color: #09090b;
    font-family: Arimo, -apple-system, "Segoe UI", Roboto, sans-serif;
  }
  main { max-width: 34rem; padding: 2.5rem; text-align: center; }
  .code {
    font: 700 4rem/1 Tinos, "Times New Roman", serif;
    letter-spacing: -0.05em;
  }
  h1 { font: 600 1.25rem/1.4 Arimo, sans-serif; margin: 1rem 0 0.5rem; }
  p { font-size: 0.9rem; line-height: 1.6; color: #52525b; margin: 0 0 1.5rem; }
  a {
    display: inline-block;
    padding: 0.6rem 1rem;
    border: 1px solid #e4e4e7;
    border-radius: 2px;
    color: #09090b;
    text-decoration: none;
    font-size: 0.85rem;
  }
  @media (prefers-color-scheme: dark) {
    body { background: #09090b; color: #fafafa; }
    p { color: #a1a1aa; }
    a { border-color: #27272a; color: #fafafa; }
  }
</style>
</head>
<body>
<main>
  <div class="code">404</div>
  <h1>Page not found</h1>
  <p>The page you requested is not part of this portal. It may have moved or never existed.</p>
  <a href="/">Return to the portal index</a>
</main>
</body>
</html>
`

// notFoundCapture records the status the file server chose. http.FileServer
// answers a missing path with http.NotFound; its plain-text body is dropped
// and replaced by notFoundHTML once the handler returns.
type notFoundCapture struct {
	http.ResponseWriter
	status   int
	notFound bool
}

func (w *notFoundCapture) WriteHeader(status int) {
	w.status = status
	if status == http.StatusNotFound {
		w.notFound = true
		return
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *notFoundCapture) Write(p []byte) (int, error) {
	if w.notFound {
		return len(p), nil
	}
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

// serveHandler returns the HTTP handler mounted at the root of a compiled
// portal. /healthz answers without touching disk. Missing paths get a styled
// 404 page instead of the file server's plain-text body.
func serveHandler(dir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, "ok\n")
	})
	files := http.FileServer(http.Dir(dir))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capture := &notFoundCapture{ResponseWriter: w}
		files.ServeHTTP(capture, r)
		if capture.notFound {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, notFoundHTML)
		}
	}))
	return mux
}

// defaultServePort is the port `portal serve` uses when nothing overrides it.
const defaultServePort = "9909"

// defaultServeAddr returns the listen address `portal serve` uses when --addr
// is not given. Resolution order:
//
//  1. PORTAL_ADDR, when set, is used verbatim.
//  2. Otherwise the port is PORTAL_PORT, or defaultServePort.
//  3. The host is TAILSCALE_IP, or the IPv4 of tailscale0 resolved at call time.
//  4. With no Tailscale address, the address is just ":" + port.
func defaultServeAddr() string {
	if addr := strings.TrimSpace(os.Getenv("PORTAL_ADDR")); addr != "" {
		return addr
	}

	port := strings.TrimSpace(os.Getenv("PORTAL_PORT"))
	if port == "" {
		port = defaultServePort
	}

	host := strings.TrimSpace(os.Getenv("TAILSCALE_IP"))
	if host == "" {
		host = tailscaleIPv4()
	}
	if host == "" {
		return net.JoinHostPort("", port)
	}
	return net.JoinHostPort(host, port)
}

// tailscaleIPv4 returns the first non-loopback IPv4 on tailscale0, or "" when
// the interface is absent or has no usable address.
func tailscaleIPv4() string {
	iface, err := net.InterfaceByName("tailscale0")
	if err != nil {
		return ""
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return ""
}

// runServe implements `portal serve`.

func runServe(args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("serve", stderr)
	addr := flags.String("addr", defaultServeAddr(), "listen address")
	dir := flags.String("dir", "./portal", "directory holding the compiled portal")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: portal serve [flags]\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}

	info, err := os.Stat(*dir)
	if err != nil || !info.IsDir() {
		fmt.Fprintf(stderr, "portal serve: %s is not a directory, run portal build first\n", *dir)
		return exitFail
	}

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(stderr, "portal serve: %v\n", err)
		return exitFail
	}

	server := &http.Server{
		Handler:           serveHandler(*dir),
		ReadHeaderTimeout: 5 * time.Second,
	}

	fmt.Fprintf(stdout, "portal serve: http://%s serving %s\n", listener.Addr().String(), *dir)

	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-signals.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(stderr, "portal serve: %v\n", err)
		return exitFail
	}
	return exitOK
}

// ---------------------------------------------------------------------------
// mcp
// ---------------------------------------------------------------------------

// rpcRequest is one JSON-RPC 2.0 request frame.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// rpcError is the JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcResponse is one JSON-RPC 2.0 response frame.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// paramSpec documents one component parameter.
type paramSpec struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// componentSpec is one entry of the embedded component vault.
type componentSpec struct {
	Name     string      `json:"name"`
	Summary  string      `json:"summary"`
	Params   []paramSpec `json:"params"`
	Template string      `json:"template"`
}

// componentCatalog is the read-only vault the MCP tools expose. It mirrors the
// wrappers documented in docs/dev/ARCHITECTURE.md sections 2 and 3.
func componentCatalog() []componentSpec {
	return []componentSpec{
		{
			Name:    "thesis-card",
			Summary: "Opens a study with its one-sentence claim and the evidence that carries it.",
			Params: []paramSpec{
				{Name: "title", Type: "string", Required: true, Description: "Study title."},
				{Name: "thesis", Type: "string", Required: true, Description: "The single claim the study defends."},
				{Name: "evidence", Type: "string", Required: true, Description: "The measurement or source that carries the claim."},
				{Name: "source", Type: "string", Required: false, Description: "Optional citation line."},
			},
			Template: `<section class="thesis-card" aria-label="Thesis"><p class="thesis-card-eyebrow">Thesis</p><h2 class="thesis-card-title">{{title}}</h2><p class="thesis-card-claim">{{thesis}}</p><p class="thesis-card-evidence">{{evidence}}</p>{{source}}</section>`,
		},
		{
			Name:    "metric-delta",
			Summary: "One measured quantity with its change and direction.",
			Params: []paramSpec{
				{Name: "label", Type: "string", Required: true, Description: "What is being measured."},
				{Name: "value", Type: "string", Required: true, Description: "The measured value, unit included."},
				{Name: "delta", Type: "string", Required: true, Description: "The change against the reference run."},
				{Name: "direction", Type: "up|down|flat", Required: true, Description: "Direction of the change."},
				{Name: "context", Type: "string", Required: false, Description: "Optional reference run, baseline, or caveat."},
			},
			Template: `<dl class="metric-delta metric-delta-{{direction}}"><dt class="metric-delta-label">{{label}}</dt><dd class="metric-delta-value">{{value}}</dd><dd class="metric-delta-change">{{delta}}</dd><dd class="metric-delta-context">{{context}}</dd></dl>`,
		},
		{
			Name:    "shell-3-zone",
			Summary: "Three-zone reader shell: navigation, the study body, and the inspector.",
			Params: []paramSpec{
				{Name: "title", Type: "string", Required: true, Description: "Study title rendered as the page heading."},
				{Name: "content", Type: "string", Required: true, Description: "Compiled study body."},
				{Name: "sidebar", Type: "string", Required: true, Description: "Navigation markup for the left zone."},
				{Name: "inspector", Type: "string", Required: false, Description: "Optional right zone."},
			},
			Template: `<div class="shell shell-3-zone"><aside class="zone zone-sidebar">{{sidebar}}</aside><main class="zone zone-content"><h1 class="zone-title">{{title}}</h1><article class="study-body">{{content}}</article></main><aside class="zone zone-inspector">{{inspector}}</aside></div>`,
		},
		{
			Name:    "dashboard-grid",
			Summary: "High-density multi-lane research dashboard grid for portfolio overviews.",
			Params: []paramSpec{
				{Name: "title", Type: "string", Required: true, Description: "Dashboard main headline."},
				{Name: "kicker", Type: "string", Required: true, Description: "Eyebrow tag or lab identifier."},
				{Name: "content", Type: "string", Required: true, Description: "Multi-lane research cards and study lists."},
				{Name: "lead", Type: "string", Required: false, Description: "Optional subheader narrative."},
				{Name: "metrics", Type: "string", Required: false, Description: "Optional key metric strip markup."},
			},
			Template: `<div class="dashboard-grid"><header class="dashboard-header"><div class="dashboard-eyebrow">{{kicker}}</div><h1 class="dashboard-title">{{title}}</h1><p class="dashboard-lead">{{lead}}</p></header><section class="dashboard-metrics">{{metrics}}</section><main class="dashboard-lanes">{{content}}</main></div>`,
		},
		{
			Name:    "project-hero",
			Summary: "Project overview cover banner with status, version, and author metadata.",
			Params: []paramSpec{
				{Name: "title", Type: "string", Required: true, Description: "Project or study title."},
				{Name: "category", Type: "string", Required: true, Description: "Domain badge or track name."},
				{Name: "lead", Type: "string", Required: true, Description: "Lead abstract summary."},
				{Name: "status", Type: "string", Required: true, Description: "Current lifecycle state."},
				{Name: "version", Type: "string", Required: false, Description: "Optional version or release tag."},
				{Name: "author", Type: "string", Required: false, Description: "Optional primary author or lab team."},
			},
			Template: `<header class="project-hero"><div class="project-hero-badge">{{category}}</div><h1 class="project-hero-title">{{title}}</h1><p class="project-hero-lead">{{lead}}</p><div class="project-hero-meta"><span>Status: {{status}}</span><span>Version: {{version}}</span><span>Author: {{author}}</span></div></header>`,
		},
		{
			Name:    "mobile-sheet",
			Summary: "Responsive slide-up bottom sheet drawer for mobile viewports.",
			Params: []paramSpec{
				{Name: "id", Type: "string", Required: true, Description: "DOM element id."},
				{Name: "title", Type: "string", Required: true, Description: "Drawer header title."},
				{Name: "content", Type: "string", Required: true, Description: "Drawer body contents."},
			},
			Template: `<aside class="mobile-sheet" id="{{id}}"><div class="mobile-sheet-drawer"><h2>{{title}}</h2><div class="mobile-sheet-body">{{content}}</div></div></aside>`,
		},
		{
			Name:    "callout",
			Summary: "Monograph semantic callout for NOTE, WARNING and IMPORTANT alerts.",
			Params: []paramSpec{
				{Name: "kind", Type: "NOTE|WARNING|IMPORTANT", Required: true, Description: "Callout severity."},
				{Name: "body", Type: "string", Required: true, Description: "Inner HTML or text."},
			},
			Template: `<aside class="callout callout-{{kind}}">{{body}}</aside>`,
		},
		{
			Name:    "data-table",
			Summary: "Responsive table wrapper that preserves horizontal scroll on mobile.",
			Params: []paramSpec{
				{Name: "body", Type: "string", Required: true, Description: "Table markup."},
			},
			Template: `<div class="table-wrap"><table class="data-table">{{body}}</table></div>`,
		},
		{
			Name:    "mermaid-frame",
			Summary: "Diagram frame around a Mermaid source block.",
			Params: []paramSpec{
				{Name: "source", Type: "string", Required: true, Description: "Mermaid diagram source."},
			},
			Template: `<div class="mermaid-frame"><pre class="mermaid">{{source}}</pre></div>`,
		},
		{
			Name:    "ascii-frame",
			Summary: "Monospace frame for UTF-8 box drawings.",
			Params: []paramSpec{
				{Name: "body", Type: "string", Required: true, Description: "ASCII art."},
			},
			Template: `<div class="ascii-frame"><pre><code class="ascii-art">{{body}}</code></pre></div>`,
		},
		{
			Name:    "study-card",
			Summary: "Canonical scientific section container.",
			Params: []paramSpec{
				{Name: "title", Type: "string", Required: false, Description: "Optional section heading."},
				{Name: "body", Type: "string", Required: true, Description: "Section body."},
			},
			Template: `<section class="study-card"><h2>{{title}}</h2>{{body}}</section>`,
		},		{
			Name:    "section-stepper",
			Summary: "Sequential study pagination footer with previous and next actions.",
			Params: []paramSpec{
				{Name: "prev_url", Type: "string", Required: false, Description: "URL of the previous study."},
				{Name: "prev_title", Type: "string", Required: false, Description: "Title of the previous study."},
				{Name: "next_url", Type: "string", Required: false, Description: "URL of the next study."},
				{Name: "next_title", Type: "string", Required: false, Description: "Title of the next study."},
			},
			Template: `<nav class="section-stepper">{{prev_url}}{{prev_title}}{{next_url}}{{next_title}}</nav>`,
		},
		{
			Name:    "roadmap-horizontal",
			Summary: "Three-step horizontal validation milestone pipeline.",
			Params: []paramSpec{
				{Name: "title", Type: "string", Required: false, Description: "Roadmap section title."},
				{Name: "step1_status", Type: "string", Required: true, Description: "Status of step 1."},
				{Name: "step1_title", Type: "string", Required: true, Description: "Title of step 1."},
				{Name: "step1_desc", Type: "string", Required: true, Description: "Description of step 1."},
				{Name: "step2_status", Type: "string", Required: true, Description: "Status of step 2."},
				{Name: "step2_title", Type: "string", Required: true, Description: "Title of step 2."},
				{Name: "step2_desc", Type: "string", Required: true, Description: "Description of step 2."},
				{Name: "step3_status", Type: "string", Required: true, Description: "Status of step 3."},
				{Name: "step3_title", Type: "string", Required: true, Description: "Title of step 3."},
				{Name: "step3_desc", Type: "string", Required: true, Description: "Description of step 3."},
			},
			Template: `<div class="roadmap-horizontal">{{title}}{{step1_status}}{{step1_title}}{{step1_desc}}{{step2_status}}{{step2_title}}{{step2_desc}}{{step3_status}}{{step3_title}}{{step3_desc}}</div>`,
		},
		{
			Name:    "figure-grid",
			Summary: "Three-column analytical figure comparison grid.",
			Params: []paramSpec{
				{Name: "col1_title", Type: "string", Required: true, Description: "Title for column 1."},
				{Name: "col1_content", Type: "string", Required: true, Description: "Content/chart for column 1."},
				{Name: "col2_title", Type: "string", Required: true, Description: "Title for column 2."},
				{Name: "col2_content", Type: "string", Required: true, Description: "Content/chart for column 2."},
				{Name: "col3_title", Type: "string", Required: true, Description: "Title for column 3."},
				{Name: "col3_content", Type: "string", Required: true, Description: "Content/chart for column 3."},
			},
			Template: `<div class="figure-grid">{{col1_title}}{{col1_content}}{{col2_title}}{{col2_content}}{{col3_title}}{{col3_content}}</div>`,
		},
		{
			Name:    "interactive-viewport",
			Summary: "16:9 stage viewport for sensor recordings and visual feeds.",
			Params: []paramSpec{
				{Name: "title", Type: "string", Required: true, Description: "Feed title."},
				{Name: "feed_caption", Type: "string", Required: true, Description: "Feed caption or placeholder text."},
				{Name: "footer_label", Type: "string", Required: true, Description: "Footer status text."},
				{Name: "metrics", Type: "string", Required: true, Description: "Stream telemetry or metrics summary."},
			},
			Template: `<div class="interactive-viewport">{{title}}{{feed_caption}}{{footer_label}}{{metrics}}</div>`,
		},

	}
}

// mcpServer holds the state shared by consecutive MCP frames.
type mcpServer struct {
	themePath string
	out       io.Writer
	errOut    io.Writer
}

// runMCP implements `portal mcp`: a JSON-RPC 2.0 loop over stdin and stdout.
func runMCP(args []string, in io.Reader, stdout, stderr io.Writer) int {
	flags := newFlagSet("mcp", stderr)
	themePath := flags.String("theme", defaultThemePath, "portal.theme.json the tools read and write")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: portal mcp [flags]\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}

	server := &mcpServer{themePath: *themePath, out: stdout, errOut: stderr}
	return server.serve(in)
}

// serve reads newline-delimited frames until stdin closes.
func (s *mcpServer) serve(in io.Reader) int {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !s.handleFrame([]byte(line)) {
			return exitFail
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(s.errOut, "portal mcp: %v\n", err)
		return exitFail
	}
	return exitOK
}

// handleFrame decodes one frame, answers it when it carries an id, and reports
// whether the stream may continue.
func (s *mcpServer) handleFrame(raw []byte) bool {
	var request rpcRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		s.write(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error: " + err.Error()}})
		return true
	}

	isNotification := len(request.ID) == 0 || string(request.ID) == "null"
	if isNotification {
		// notifications/initialized and cancelled take no reply.
		return true
	}

	result, rpcErr := s.dispatch(request)
	response := rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: result, Error: rpcErr}
	s.write(response)
	return true
}

// dispatch routes a request to its handler.
func (s *mcpServer) dispatch(request rpcRequest) (any, *rpcError) {
	switch request.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "portal", "version": Version},
		}, nil

	case "ping":
		return map[string]any{}, nil

	case "tools/list":
		tools := make([]map[string]any, 0, 5)
		for _, component := range componentCatalog() {
			tools = append(tools, map[string]any{
				"name":        toolName(component.Name),
				"description": component.Summary,
			})
		}
		tools = append(tools,
			map[string]any{"name": "list_components", "description": "List the embedded portal components."},
			map[string]any{"name": "get_theme", "description": "Return the active portal theme JSON."},
			map[string]any{"name": "set_theme", "description": "Set the density preset in portal.theme.json."},
		)
		return map[string]any{"tools": tools}, nil

	case "tools/call":
		return s.callTool(request.Params)

	default:
		return nil, &rpcError{Code: -32601, Message: "method not found: " + request.Method}
	}
}

// toolName is the MCP tool that renders one component.
func toolName(component string) string { return "render_" + strings.ReplaceAll(component, "-", "_") }

// callParams is the tools/call payload.
type callParams struct {
	Name      string            `json:"name"`
	Arguments map[string]string `json:"arguments"`
}

// callTool executes a tools/call request.
func (s *mcpServer) callTool(raw json.RawMessage) (any, *rpcError) {
	var params callParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, &rpcError{Code: -32602, Message: "invalid params: " + err.Error()}
	}
	if params.Arguments == nil {
		params.Arguments = map[string]string{}
	}

	switch params.Name {
	case "list_components":
		names := make([]string, 0, len(componentCatalog()))
		for _, component := range componentCatalog() {
			names = append(names, component.Name)
		}
		return textResult(strings.Join(names, "\n")), nil

	case "get_theme":
		theme, found, err := loadTheme(s.themePath)
		if err != nil {
			return nil, &rpcError{Code: -32603, Message: err.Error()}
		}
		raw, err := json.MarshalIndent(theme, "", "  ")
		if err != nil {
			return nil, &rpcError{Code: -32603, Message: err.Error()}
		}
		source := s.themePath
		if !found {
			source = s.themePath + " (built-in default)"
		}
		return textResult(source + "\n" + string(raw)), nil

	case "set_theme":
		theme, _, err := loadTheme(s.themePath)
		if err != nil {
			return nil, &rpcError{Code: -32603, Message: err.Error()}
		}
		density := params.Arguments["density"]
		if density == "" {
			return nil, &rpcError{Code: -32602, Message: "set_theme needs a density argument"}
		}
		if _, ok := theme.SpacingScale.Options[density]; !ok {
			return nil, &rpcError{Code: -32602, Message: "unknown density " + density}
		}
		theme.Density = density
		theme.SpacingScale.Choice = density
		if err := theme.WriteFile(s.themePath); err != nil {
			return nil, &rpcError{Code: -32603, Message: err.Error()}
		}
		return textResult("density set to " + density), nil

	case "get_component_spec", "render_component":
		component, ok := findComponent(params.Arguments["component"])
		if !ok {
			component, ok = findComponent(strings.TrimPrefix(params.Name, "render_"))
		}
		if !ok {
			return nil, &rpcError{Code: -32602, Message: "unknown component"}
		}
		if params.Name == "get_component_spec" {
			raw, err := json.MarshalIndent(component, "", "  ")
			if err != nil {
				return nil, &rpcError{Code: -32603, Message: err.Error()}
			}
			return textResult(string(raw)), nil
		}
		return textResult(renderComponent(component, params.Arguments)), nil
	}

	// render_<component> tools.
	component, ok := findComponent(strings.TrimPrefix(params.Name, "render_"))
	if !ok {
		return nil, &rpcError{Code: -32602, Message: "unknown tool " + params.Name}
	}
	return textResult(renderComponent(component, params.Arguments)), nil
}

// textResult wraps text in the MCP content envelope.
func textResult(text string) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}
}

// findComponent looks a component up by name or by underscore spelling.
func findComponent(name string) (componentSpec, bool) {
	name = strings.ReplaceAll(name, "_", "-")
	for _, component := range componentCatalog() {
		if component.Name == name {
			return component, true
		}
	}
	return componentSpec{}, false
}

// renderComponent fills a component template from arguments. Substituted values
// are the caller's markup and pass through unescaped, matching the vault's
// inline-paste purpose.
func renderComponent(component componentSpec, arguments map[string]string) string {
	out := component.Template
	for _, param := range component.Params {
		value := arguments[param.Name]
		if value == "" {
			value = arguments[strings.ReplaceAll(param.Name, "-", "_")]
		}
		if param.Name == "kind" {
			value = strings.ToLower(value)
		}
		out = strings.ReplaceAll(out, "{{"+param.Name+"}}", value)
	}
	return out
}

// write emits one response frame.
func (s *mcpServer) write(response rpcResponse) {
	encoder := json.NewEncoder(s.out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(response); err != nil {
		fmt.Fprintf(s.errOut, "portal mcp: write response: %v\n", err)
	}
}

// ---------------------------------------------------------------------------
// doctor
// ---------------------------------------------------------------------------

// check is one doctor finding.
type check struct {
	Name   string
	Status string // ok, warn, fail
	Detail string
}

// runDoctor implements `portal doctor`.
func runDoctor(args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("doctor", stderr)
	themePath := flags.String("theme", defaultThemePath, "portal.theme.json to validate")
	output := flags.String("output", "./portal", "output directory to probe")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: portal doctor [flags]\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}

	checks := []check{{Name: "binary", Status: "ok", Detail: "portal " + Version}}
	failed := false

	sources, err := discoverMarkdown(".", *output)
	switch {
	case err != nil:
		checks = append(checks, check{"markdown", "fail", err.Error()})
		failed = true
	case len(sources) == 0:
		checks = append(checks, check{"markdown", "warn", "no .md files in the working directory"})
	default:
		checks = append(checks, check{"markdown", "ok", fmt.Sprintf("%d .md file(s)", len(sources))})
	}

	theme, found, err := loadTheme(*themePath)
	switch {
	case err != nil:
		checks = append(checks, check{"theme", "fail", err.Error()})
		failed = true
	case !found:
		checks = append(checks, check{"theme", "warn", *themePath + " missing, built-in " + theme.Theme + " used"})
	default:
		checks = append(checks, check{"theme", "ok", fmt.Sprintf("%s, density %s", *themePath, theme.Density)})
	}

	components := componentCatalog()
	if len(components) == 0 {
		checks = append(checks, check{"components", "fail", "embedded component vault is empty"})
		failed = true
	} else {
		checks = append(checks, check{"components", "ok", fmt.Sprintf("%d component(s)", len(components))})
	}

	if err := probeWritable(*output); err != nil {
		checks = append(checks, check{"output", "fail", err.Error()})
		failed = true
	} else {
		checks = append(checks, check{"output", "ok", *output + " writable"})
	}

	for _, finding := range checks {
		fmt.Fprintf(stdout, "[%s] %-12s %s\n", finding.Status, finding.Name, finding.Detail)
	}
	if failed {
		fmt.Fprintln(stderr, "portal doctor: environment cannot build a portal")
		return exitFail
	}
	return exitOK
}

// probeWritable creates and removes a probe file inside dir, leaving no trace.
func probeWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	file, err := os.CreateTemp(dir, ".doctor-*")
	if err != nil {
		return fmt.Errorf("%s is not writable: %w", dir, err)
	}
	name := file.Name()
	file.Close()
	return os.Remove(name)
}

//go:embed style.css
var defaultStyleCSS string
