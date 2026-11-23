// Package compiler turns a tree of Markdown studies into static HTML pages.
//
// One exported call, Compile, walks a source directory, parses every Markdown
// document with the Goldmark CommonMark parser, wraps the structural elements
// the Monograph design system expects, and writes one HTML page per source
// file. Everything else here is unexported: callers never see an AST node, a
// renderer or a transformer, only Options in and Result out.
//
// The four stages of docs/dev/ARCHITECTURE.md section 2 are implemented as
// written:
//
//	stage 1  strip YAML frontmatter and lift GitHub alerts out of blockquote
//	         syntax before the tree is built
//	stage 2  walk the Goldmark AST to wrap the six-part scientific canon in
//	         .study-card containers, pipe tables in .table-wrap/.data-table,
//	         mermaid fences in .mermaid-frame and UTF-8 box drawings in
//	         .ascii-frame
//	stage 3  rewrite intra-corpus .md destinations to their .html targets,
//	         preserving #anchor fragments
//	stage 4  wrap each rendered body in a page shell
//
// Page targets follow cmd/portal's naming so the two never disagree: a
// README.md or index.md becomes index.html, every other file becomes the
// slugified base name with an .html extension, under the source directory.
package compiler

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// CSS class names emitted by the compiler. They are the contract between this
// package and style.css; docs/dev/ARCHITECTURE.md section 2 names each one.
const (
	ClassStudyCard    = "study-card"
	ClassTableWrap    = "table-wrap"
	ClassDataTable    = "data-table"
	ClassMermaid      = "mermaid-frame"
	ClassMermaidBody  = "mermaid"
	ClassASCII        = "ascii-frame"
	ClassASCIIContent = "ascii-content"
	ClassASCIIArt     = "ascii-art"
	ClassCallout      = "callout"
)

// rendererPriority places the Monograph renderer ahead of the built-in HTML
// renderer (1000) and the GFM table renderer (500). goldmark registers node
// renderers from highest priority down and the last registration wins, so a
// lower number overrides both.
const rendererPriority = 100

// Options configures one Compile run. SourceDir and OutputDir are required;
// every other field is an override for a case the defaults miss.
type Options struct {
	// SourceDir is the root of the Markdown corpus.
	SourceDir string
	// OutputDir receives the compiled pages. It is created when missing and
	// skipped when it sits inside SourceDir.
	OutputDir string
	// Title is the site title used in the page shell. It defaults to
	// "Research Portal Studio".
	Title string
	// Targets overrides the output file name of a document, keyed by slash
	// separated source path relative to SourceDir.
	Targets map[string]string
	// Links adds link rewrites beyond the ones derived from discovered
	// documents, keyed by the .md destination as authored.
	Links map[string]string
	// Shell replaces the built-in page shell. The placeholders {{title}},
	// {{site_title}} and {{content}} are substituted.
	Shell string
	// DisableCanon leaves headings unwrapped, for a corpus that is not
	// organised as a scientific study.
	DisableCanon bool
}

// Document is one compiled source file.
type Document struct {
	// Source is the slash separated path relative to SourceDir.
	Source string
	// Target is the slash separated output path relative to OutputDir.
	Target string
	// Title is the frontmatter title, else the first level-one heading, else
	// the file base name.
	Title string
	// Body is the rendered and wrapped document body, without the page shell.
	Body string
}

// Result reports one Compile run.
type Result struct {
	// OutputDir is the absolute directory the pages were written to.
	OutputDir string
	// Documents holds every page written, sorted by Source.
	Documents []Document
}

// Compile renders every Markdown document under opts.SourceDir into an HTML
// page under opts.OutputDir.
//
// Link rewriting is corpus aware: the .md to .html map is derived from the
// documents actually discovered, so a link to a file outside the corpus is
// left untouched. An empty corpus is an error rather than an empty portal,
// because a silent zero tells the operator nothing.
func Compile(opts Options) (Result, error) {
	if strings.TrimSpace(opts.SourceDir) == "" {
		return Result{}, fmt.Errorf("compiler: source directory is required")
	}
	if strings.TrimSpace(opts.OutputDir) == "" {
		return Result{}, fmt.Errorf("compiler: output directory is required")
	}

	source, err := filepath.Abs(opts.SourceDir)
	if err != nil {
		return Result{}, fmt.Errorf("compiler: resolve source %s: %w", opts.SourceDir, err)
	}
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		return Result{}, fmt.Errorf("compiler: source %s is not a directory", opts.SourceDir)
	}

	output, err := filepath.Abs(opts.OutputDir)
	if err != nil {
		return Result{}, fmt.Errorf("compiler: resolve output %s: %w", opts.OutputDir, err)
	}

	sources, err := discover(source, output)
	if err != nil {
		return Result{}, err
	}
	if len(sources) == 0 {
		return Result{}, fmt.Errorf("compiler: no Markdown files found under %s", opts.SourceDir)
	}

	targets := make(map[string]string, len(sources))
	links := make(map[string]string, len(sources))
	for _, rel := range sources {
		target := targetName(rel)
		if override, ok := opts.Targets[rel]; ok && strings.TrimSpace(override) != "" {
			target = path.Clean(filepath.ToSlash(override))
		}
		targets[rel] = target
		links[rel] = target
	}
	for from, to := range opts.Links {
		links[cleanLink(from)] = cleanLink(to)
	}

	if err := os.MkdirAll(output, 0o755); err != nil {
		return Result{}, fmt.Errorf("compiler: create output %s: %w", opts.OutputDir, err)
	}

	result := Result{OutputDir: output, Documents: make([]Document, 0, len(sources))}
	for _, rel := range sources {
		raw, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(rel)))
		if err != nil {
			return Result{}, fmt.Errorf("compiler: read %s: %w", rel, err)
		}
		body, title, err := renderDocument(raw, links, !opts.DisableCanon)
		if err != nil {
			return Result{}, fmt.Errorf("compiler: render %s: %w", rel, err)
		}
		if title == "" {
			title = baseName(rel)
		}

		page := renderShell(opts.Shell, opts.Title, title, body)
		destination := filepath.Join(output, filepath.FromSlash(targets[rel]))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return Result{}, fmt.Errorf("compiler: create directory for %s: %w", targets[rel], err)
		}
		if err := os.WriteFile(destination, []byte(page), 0o644); err != nil {
			return Result{}, fmt.Errorf("compiler: write %s: %w", targets[rel], err)
		}

		result.Documents = append(result.Documents, Document{
			Source: rel,
			Target: targets[rel],
			Title:  title,
			Body:   body,
		})
	}

	sort.SliceStable(result.Documents, func(i, j int) bool {
		return result.Documents[i].Source < result.Documents[j].Source
	})
	return result, nil
}

// renderDocument implements stages 1 to 3 for one document and returns the
// body together with the title it could find.
func renderDocument(raw []byte, links map[string]string, canon bool) (string, string, error) {
	body, frontmatterTitle := stripFrontmatter(raw)
	body = preprocessAlerts(body)

	transformers := []util.PrioritizedValue{
		util.Prioritized(&linkTransformer{links: links}, 300),
		util.Prioritized(&frameTransformer{}, 200),
	}
	if canon {
		transformers = append(transformers, util.Prioritized(&canonTransformer{}, 100))
	}

	markdown := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithParserOptions(parser.WithASTTransformers(transformers...)),
		goldmark.WithRendererOptions(
			gmhtml.WithUnsafe(),
			renderer.WithNodeRenderers(util.Prioritized(&monographRenderer{}, rendererPriority)),
		),
	)

	var rendered bytes.Buffer
	if err := markdown.Convert(body, &rendered); err != nil {
		return "", "", err
	}

	title := frontmatterTitle
	if title == "" {
		title = headingTitle(body)
	}
	return rendered.String(), title, nil
}

// renderShell wraps one body in the page shell. An empty shell selects the
// built-in one.
func renderShell(shell, siteTitle, title, body string) string {
	if siteTitle == "" {
		siteTitle = "Research Portal Studio"
	}
	if shell == "" {
		shell = defaultShell
	}
	replacer := strings.NewReplacer(
		"{{site_title}}", stdhtml.EscapeString(siteTitle),
		"{{title}}", stdhtml.EscapeString(title),
		"{{content}}", body,
	)
	return replacer.Replace(shell)
}

// defaultShell is the minimal document the compiler emits when the caller does
// not supply one. It links the portal stylesheet and keeps the body inside the
// .markdown-body container style.css positions.
const defaultShell = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{title}} - {{site_title}}</title>
<link rel="stylesheet" href="style.css">
</head>
<body>
<main class="markdown-body">
{{content}}
</main>
</body>
</html>
`

// ---------------------------------------------------------------------------
// stage 1: frontmatter and alerts
// ---------------------------------------------------------------------------

// stripFrontmatter removes a leading YAML block and returns its title field
// when the block names one.
func stripFrontmatter(raw []byte) ([]byte, string) {
	document := strings.TrimPrefix(string(raw), "\ufeff")
	if !strings.HasPrefix(document, "---\n") && !strings.HasPrefix(document, "---\r\n") {
		return []byte(document), ""
	}

	rest := document[strings.Index(document, "\n")+1:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return []byte(document), ""
	}
	header := rest[:end]
	body := strings.TrimPrefix(rest[end+len("\n---"):], "\r")
	body = strings.TrimPrefix(body, "\n")

	title := ""
	for _, line := range strings.Split(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "title") {
			title = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return []byte(body), title
}

// headingTitle returns the text of the first level-one heading.
func headingTitle(body []byte) string {
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

// alertKinds maps a GitHub alert marker to its callout class and label, the
// same five classes style.css defines.
var alertKinds = map[string]string{
	"NOTE":      "callout-info",
	"TIP":       "callout-subtle",
	"IMPORTANT": "callout-info",
	"WARNING":   "callout-warn",
	"CAUTION":   "callout-error",
}

// preprocessAlerts rewrites GitHub alert blockquotes into a closed callout div
// around Markdown body text.
//
// The div is closed on its own line before any following block, because an
// unbalanced raw <div> makes Goldmark swallow every later block into raw HTML.
// Commit 982da4a fixed exactly that loss for the Python compiler; this is the
// same fix on the Go path.
func preprocessAlerts(body []byte) []byte {
	lines := strings.Split(string(body), "\n")
	out := make([]string, 0, len(lines))

	fence := fenceState{}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if marker, run := fenceMarker(line); run > 0 {
			fence = fence.toggle(marker, run)
			out = append(out, line)
			continue
		}
		if fence.open() {
			// A documented example inside a fence must stay an example.
			out = append(out, line)
			continue
		}

		kind, rest, ok := parseAlertMarker(line)
		if !ok {
			out = append(out, line)
			continue
		}

		var quoted []string
		j := i + 1
		for ; j < len(lines); j++ {
			line := lines[j]
			if !strings.HasPrefix(strings.TrimLeft(line, " \t"), ">") {
				break
			}
			quoted = append(quoted, stripQuoteMarker(line))
		}
		i = j - 1

		out = append(out, fmt.Sprintf(`<div class="%s %s">`, ClassCallout, alertKinds[kind]))
		heading := "<strong>" + kind + ":</strong>"
		if rest != "" {
			heading += " " + rest
		}
		out = append(out, heading, "")

		// Trim the blank lines the quote marker left behind so the callout
		// does not open with an empty paragraph.
		for len(quoted) > 0 && strings.TrimSpace(quoted[0]) == "" {
			quoted = quoted[1:]
		}
		for len(quoted) > 0 && strings.TrimSpace(quoted[len(quoted)-1]) == "" {
			quoted = quoted[:len(quoted)-1]
		}
		if len(quoted) > 0 {
			out = append(out, quoted...)
			out = append(out, "")
		}
		out = append(out, "</div>", "")
	}
	return []byte(strings.Join(out, "\n"))
}

// parseAlertMarker recognises a column-zero "> [!NOTE] optional title".
//
// An indented marker is left alone on purpose: rewriting it would emit a div at
// the left margin and break the list item the quote was nested in.
func parseAlertMarker(line string) (kind, rest string, ok bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if trimmed != line || !strings.HasPrefix(trimmed, ">") {
		return "", "", false
	}
	content := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
	if !strings.HasPrefix(content, "[!") {
		return "", "", false
	}
	end := strings.Index(content, "]")
	if end < 0 {
		return "", "", false
	}
	kind = strings.ToUpper(strings.TrimSpace(content[2:end]))
	if _, known := alertKinds[kind]; !known {
		return "", "", false
	}
	return kind, strings.TrimSpace(content[end+1:]), true
}

// fenceState tracks whether a line sits inside a fenced code block, so alert
// markers shown as examples are not rewritten into callouts.
type fenceState struct {
	marker byte
	length int
}

// open reports whether a fence is currently open.
func (f fenceState) open() bool { return f.length > 0 }

// toggle applies one fence line to the state.
func (f fenceState) toggle(marker byte, length int) fenceState {
	if f.open() {
		if marker == f.marker && length >= f.length {
			return fenceState{}
		}
		return f
	}
	return fenceState{marker: marker, length: length}
}

// fenceMarker reports the fence character and run length when the line opens or
// closes a fenced code block (up to three spaces of indentation).
func fenceMarker(line string) (byte, int) {
	trimmed := line
	for i := 0; i < 3 && strings.HasPrefix(trimmed, " "); i++ {
		trimmed = trimmed[1:]
	}
	if strings.HasPrefix(trimmed, " ") || len(trimmed) < 3 {
		return 0, 0
	}
	marker := trimmed[0]
	if marker != '`' && marker != '~' {
		return 0, 0
	}
	run := 0
	for run < len(trimmed) && trimmed[run] == marker {
		run++
	}
	if run < 3 {
		return 0, 0
	}
	return marker, run
}

// stripQuoteMarker removes one level of blockquote marker.
func stripQuoteMarker(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	if trimmed == ">" {
		return ""
	}
	if strings.HasPrefix(trimmed, "> ") {
		return trimmed[2:]
	}
	if strings.HasPrefix(trimmed, ">") {
		return trimmed[1:]
	}
	return line
}

// ---------------------------------------------------------------------------
// stage 2: AST nodes and transformers
// ---------------------------------------------------------------------------

var (
	// kindStudyCard is the container that holds one scientific canon section.
	kindStudyCard = ast.NewNodeKind("MonographStudyCard")
	// kindMermaidFrame holds the source of one Mermaid diagram.
	kindMermaidFrame = ast.NewNodeKind("MonographMermaidFrame")
	// kindASCIIFrame holds the source of one UTF-8 box drawing.
	kindASCIIFrame = ast.NewNodeKind("MonographASCIIFrame")
)

// studyCard wraps the heading and body of one canon section.
type studyCard struct {
	ast.BaseBlock
	index int
	label string
}

// Kind implements ast.Node.
func (n *studyCard) Kind() ast.NodeKind { return kindStudyCard }

// Dump implements ast.Node.
func (n *studyCard) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Index": strconv.Itoa(n.index),
		"Label": n.label,
	}, nil)
}

// mermaidFrame replaces a mermaid fenced code block.
type mermaidFrame struct {
	ast.BaseBlock
	source []byte
}

// Kind implements ast.Node.
func (n *mermaidFrame) Kind() ast.NodeKind { return kindMermaidFrame }

// Dump implements ast.Node.
func (n *mermaidFrame) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Source": string(n.source),
	}, nil)
}

// asciiFrame replaces a fenced code block holding UTF-8 box drawing characters.
type asciiFrame struct {
	ast.BaseBlock
	source []byte
}

// Kind implements ast.Node.
func (n *asciiFrame) Kind() ast.NodeKind { return kindASCIIFrame }

// Dump implements ast.Node.
func (n *asciiFrame) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Source": string(n.source),
	}, nil)
}

// canonPart is one section of the six-part scientific canon documented in
// docs/usage/WORKFLOW_GUIDE.md section 2.
type canonPart struct {
	index    int
	label    string
	keywords []string
}

// canonParts is the canon in order. Classification picks the longest keyword
// that matches, and the earliest part on a tie, so "Methodology & Architecture"
// lands in part 4 and "Empirical Results & Measurements" in part 5.
var canonParts = []canonPart{
	{1, "Problem Definition & Motivation", []string{"problem", "motivation", "introduction"}},
	{2, "Research Questions & Objectives", []string{"question", "objective", "goal", "hypothesis", "aim"}},
	{3, "Baseline & Prior State Analysis", []string{"baseline", "prior art", "prior work", "related work", "background", "literature", "state of the art"}},
	{4, "Experimental Methodology & Architecture", []string{"method", "methodology", "architecture", "design", "implementation", "approach"}},
	{5, "Empirical Results & Measurements", []string{"result", "benchmark", "measurement", "evaluation", "experiment", "performance", "findings"}},
	{6, "Analysis & Synthesis", []string{"analysis", "discussion", "synthesis", "conclusion", "limitation", "future work", "takeaway"}},
}

// canonTransformer wraps each canon section in a .study-card node.
type canonTransformer struct{}

// Transform implements parser.ASTTransformer.
func (t *canonTransformer) Transform(document *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()

	for node := document.FirstChild(); node != nil; {
		heading, ok := node.(*ast.Heading)
		if !ok || heading.Level == 1 || heading.Level > 3 {
			node = node.NextSibling()
			continue
		}
		part, matched := classifyCanon(headingText(heading, source))
		if !matched {
			node = node.NextSibling()
			continue
		}

		card := &studyCard{index: part.index, label: part.label}
		document.ReplaceChild(document, heading, card)
		card.AppendChild(card, heading)

		next := card.NextSibling()
		for next != nil {
			if sibling, ok := next.(*ast.Heading); ok && sibling.Level <= heading.Level {
				break
			}
			following := next.NextSibling()
			document.RemoveChild(document, next)
			card.AppendChild(card, next)
			next = following
		}
		node = card.NextSibling()
	}
}

// headingText flattens the inline content of a heading.
func headingText(heading *ast.Heading, source []byte) string {
	var builder strings.Builder
	_ = ast.Walk(heading, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Text:
			builder.Write(n.Segment.Value(source))
		case *ast.String:
			builder.Write(n.Value)
		}
		return ast.WalkContinue, nil
	})
	return builder.String()
}

// classifyCanon returns the canon part a heading names, if any.
func classifyCanon(heading string) (canonPart, bool) {
	title := strings.ToLower(stripHeadingNumber(heading))
	best := canonPart{}
	bestLength := 0
	for _, part := range canonParts {
		for _, keyword := range part.keywords {
			if len(keyword) <= bestLength {
				continue
			}
			if strings.Contains(title, keyword) {
				best, bestLength = part, len(keyword)
			}
		}
	}
	return best, bestLength > 0
}

// stripHeadingNumber removes a leading "1.", "2)" or "03 " from a heading.
func stripHeadingNumber(heading string) string {
	trimmed := strings.TrimSpace(heading)
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i == 0 {
		return trimmed
	}
	rest := trimmed[i:]
	rest = strings.TrimLeft(rest, " .)-:")
	return rest
}

// frameTransformer replaces mermaid and ASCII box-drawing fenced code blocks
// with the frame nodes the design system styles.
type frameTransformer struct{}

// Transform implements parser.ASTTransformer.
func (t *frameTransformer) Transform(document *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()

	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || node.Kind() != ast.KindFencedCodeBlock {
			return ast.WalkContinue, nil
		}
		block := node.(*ast.FencedCodeBlock)
		code := block.Text(source)
		language := strings.ToLower(string(block.Language(source)))

		switch {
		case language == "mermaid" || (language == "" && looksLikeMermaid(code)):
			frame := &mermaidFrame{source: append([]byte(nil), code...)}
			block.Parent().ReplaceChild(block.Parent(), block, frame)
		case language == "ascii" || language == "text" || looksLikeASCIIBox(code):
			frame := &asciiFrame{source: append([]byte(nil), code...)}
			block.Parent().ReplaceChild(block.Parent(), block, frame)
		}
		return ast.WalkContinue, nil
	})
}

// looksLikeMermaid reports whether a fence with no language starts with one of
// the diagram keywords.
func looksLikeMermaid(code []byte) bool {
	first := strings.TrimSpace(strings.SplitN(string(code), "\n", 2)[0])
	for _, prefix := range []string{"graph ", "flowchart ", "sequenceDiagram", "classDiagram", "stateDiagram", "erDiagram", "gantt", "pie", "journey", "mindmap"} {
		if strings.HasPrefix(first, prefix) {
			return true
		}
	}
	return false
}

// boxRunes are the UTF-8 drawing characters that mark a fence as a schematic.
const boxRunes = "┌┐└┘├┤┬┴┼─│═║╔╗╚╝╠╣╦╩╬"

// looksLikeASCIIBox reports whether a fence holds UTF-8 box drawing.
func looksLikeASCIIBox(code []byte) bool {
	return strings.ContainsAny(string(code), boxRunes)
}

// linkTransformer rewrites intra-corpus .md destinations to their compiled
// targets. It runs on the AST rather than on the rendered HTML so that escape
// handling stays with the renderer.
type linkTransformer struct {
	links map[string]string
}

// Transform implements parser.ASTTransformer.
func (t *linkTransformer) Transform(document *ast.Document, reader text.Reader, _ parser.Context) {
	if len(t.links) == 0 {
		return
	}
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		link, ok := node.(*ast.Link)
		if !ok {
			return ast.WalkContinue, nil
		}
		destination := string(link.Destination)
		if rewritten, ok := t.resolve(destination); ok {
			link.Destination = []byte(rewritten)
		}
		return ast.WalkContinue, nil
	})
}

// resolve maps one destination to its compiled target, keeping any anchor.
func (t *linkTransformer) resolve(destination string) (string, bool) {
	if destination == "" || strings.Contains(destination, "://") ||
		strings.HasPrefix(destination, "#") || strings.HasPrefix(destination, "mailto:") {
		return "", false
	}

	target := destination
	fragment := ""
	if hash := strings.Index(target, "#"); hash >= 0 {
		target, fragment = target[:hash], target[hash:]
	}
	if !strings.EqualFold(path.Ext(target), ".md") {
		return "", false
	}

	key := cleanLink(unescapePath(target))
	if rewritten, ok := t.links[key]; ok {
		return rewritten + fragment, true
	}

	// A link may be written relative to a subdirectory, so fall back to the
	// longest key that the destination ends with.
	best := ""
	for candidate := range t.links {
		if candidate == "" || !strings.HasSuffix(key, "/"+candidate) {
			continue
		}
		if len(candidate) > len(best) {
			best = candidate
		}
	}
	if best != "" {
		return t.links[best] + fragment, true
	}
	return "", false
}

// unescapePath decodes the percent escapes an authored link may carry, so a
// document named "Study One.md" resolves from "Study%20One.md".
func unescapePath(destination string) string {
	if decoded, err := url.PathUnescape(destination); err == nil {
		return decoded
	}
	return destination
}

// cleanLink normalises a path for link map comparison: slash separated, no
// leading "./" or "/", no trailing slash.
func cleanLink(link string) string {
	cleaned := strings.TrimPrefix(strings.TrimSpace(filepath.ToSlash(link)), "/")
	for strings.HasPrefix(cleaned, "./") {
		cleaned = strings.TrimPrefix(cleaned, "./")
	}
	return path.Clean(cleaned)
}

// ---------------------------------------------------------------------------
// stage 2 rendering
// ---------------------------------------------------------------------------

// monographRenderer renders the wrapper nodes and the table element.
type monographRenderer struct{}

// RegisterFuncs implements renderer.NodeRenderer.
func (r *monographRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindStudyCard, r.renderStudyCard)
	reg.Register(kindMermaidFrame, r.renderMermaidFrame)
	reg.Register(kindASCIIFrame, r.renderASCIIFrame)
	reg.Register(east.KindTable, r.renderTable)
}

// renderStudyCard writes the canon container around its children.
func (r *monographRenderer) renderStudyCard(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString("</div>\n")
		return ast.WalkContinue, nil
	}
	card := node.(*studyCard)
	_, _ = fmt.Fprintf(w, "<div class=\"%s\" data-canon=\"%d\" data-canon-label=\"%s\">\n",
		ClassStudyCard, card.index, stdhtml.EscapeString(card.label))
	return ast.WalkContinue, nil
}

// renderMermaidFrame writes the diagram frame with escaped source.
func (r *monographRenderer) renderMermaidFrame(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	frame := node.(*mermaidFrame)
	if !entering {
		_, _ = w.WriteString("</div></div>\n")
		return ast.WalkContinue, nil
	}
	_, _ = fmt.Fprintf(w, "<div class=\"%s\"><div class=\"%s\">\n", ClassMermaid, ClassMermaidBody)
	_, _ = w.WriteString(stdhtml.EscapeString(strings.TrimRight(string(frame.source), "\n")))
	_, _ = w.WriteString("\n")
	return ast.WalkContinue, nil
}

// renderASCIIFrame writes the schematic frame with escaped source.
func (r *monographRenderer) renderASCIIFrame(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	frame := node.(*asciiFrame)
	if !entering {
		_, _ = w.WriteString("</code></pre></div>\n")
		return ast.WalkContinue, nil
	}
	_, _ = fmt.Fprintf(w, "<div class=\"%s\"><pre class=\"%s\"><code class=\"%s\">",
		ClassASCII, ClassASCIIContent, ClassASCIIArt)
	_, _ = w.WriteString(stdhtml.EscapeString(strings.TrimRight(string(frame.source), "\n")))
	_, _ = w.WriteString("\n")
	return ast.WalkContinue, nil
}

// renderTable wraps the GFM table in a scroll container and puts the design
// system class on the element itself. Children keep the GFM renderers.
func (r *monographRenderer) renderTable(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString("</table></div>\n")
		return ast.WalkContinue, nil
	}
	_, _ = fmt.Fprintf(w, "<div class=\"%s\"><table class=\"%s\">\n", ClassTableWrap, ClassDataTable)
	return ast.WalkContinue, nil
}

// ---------------------------------------------------------------------------
// discovery and naming
// ---------------------------------------------------------------------------

// discover returns every Markdown file under root as a slash separated path
// relative to root, skipping version control, dependencies and the output
// directory.
func discover(root, output string) ([]string, error) {
	skip := map[string]bool{".git": true, "node_modules": true, ".scratch": true}
	var found []string

	err := filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			if current != root && (skip[name] || strings.HasPrefix(name, ".")) {
				return fs.SkipDir
			}
			if abs, absErr := filepath.Abs(current); absErr == nil && abs == output {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(path.Ext(entry.Name()), ".md") {
			rel, relErr := filepath.Rel(root, current)
			if relErr != nil {
				return relErr
			}
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: walk %s: %w", root, err)
	}
	sort.Strings(found)
	return found, nil
}

// targetName maps a source path to its compiled page, matching cmd/portal.
func targetName(rel string) string {
	dir := path.Dir(rel)
	base := strings.TrimSuffix(path.Base(rel), path.Ext(rel))

	name := slugify(base) + ".html"
	if strings.EqualFold(base, "readme") || strings.EqualFold(base, "index") {
		name = "index.html"
	}
	if dir == "." || dir == "/" {
		return name
	}
	return dir + "/" + name
}

// baseName is the human readable fallback title of a source path.
func baseName(rel string) string {
	return strings.TrimSuffix(path.Base(rel), path.Ext(rel))
}

// slugify lowercases a name and reduces it to URL-safe characters.
func slugify(name string) string {
	var builder strings.Builder
	previousDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			builder.WriteRune(r)
			previousDash = false
		case r == '\'' || r == '"':
			// Dropped rather than turned into a dash, so "won't" stays "wont".
		default:
			if !previousDash {
				builder.WriteByte('-')
				previousDash = true
			}
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		slug = "page"
	}
	return slug
}
