package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// render is the test seam: one document through stages 1 to 3.
func render(t *testing.T, markdown string, links map[string]string) string {
	t.Helper()
	body, _, err := renderDocument([]byte(markdown), links, true)
	if err != nil {
		t.Fatalf("renderDocument: %v", err)
	}
	return body
}

// balanced reports whether every <div> the compiler emitted is closed, the
// failure that commit 982da4a repaired on the Python path.
func balanced(t *testing.T, body string) {
	t.Helper()
	if opened, closed := strings.Count(body, "<div"), strings.Count(body, "</div>"); opened != closed {
		t.Fatalf("unbalanced divs: %d opened, %d closed\n%s", opened, closed, body)
	}
}

func TestRenderDocumentMermaidFrame(t *testing.T) {
	body := render(t, "```mermaid\nflowchart TD\n  A[Raw] --> B[Gate]\n```\n", nil)

	for _, want := range []string{
		`<div class="mermaid-frame"><div class="mermaid">`,
		"flowchart TD",
		"A[Raw] --&gt; B[Gate]",
		"</div></div>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("mermaid frame missing %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<pre>") {
		t.Errorf("mermaid frame should replace the <pre> block, got:\n%s", body)
	}
	balanced(t, body)
}

func TestRenderDocumentASCIIFrame(t *testing.T) {
	body := render(t, "```text\n┌──────┐\n│ Host │\n└──────┘\n```\n", nil)

	if !strings.Contains(body, `<div class="ascii-frame"><pre class="ascii-content"><code class="ascii-art">`) {
		t.Fatalf("ascii frame missing in:\n%s", body)
	}
	if !strings.Contains(body, "│ Host │") {
		t.Errorf("ascii art body was lost:\n%s", body)
	}
	balanced(t, body)
}

func TestRenderDocumentLanguageFenceIsUntouched(t *testing.T) {
	body := render(t, "```go\nfmt.Println(\"hi\")\n```\n", nil)

	if !strings.Contains(body, `language-go`) {
		t.Errorf("a go fence must keep the default renderer, got:\n%s", body)
	}
	if strings.Contains(body, ClassASCII) || strings.Contains(body, ClassMermaid) {
		t.Errorf("a go fence must not be framed, got:\n%s", body)
	}
}

func TestRenderDocumentTableScroll(t *testing.T) {
	body := render(t, "| Model | Latency |\n|---|---|\n| D1-3B | 12.1 ms |\n", nil)

	for _, want := range []string{
		`<div class="table-wrap"><table class="data-table">`,
		"<thead>",
		"<tbody>",
		"<td>12.1 ms</td>",
		"</table></div>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("table scroll missing %q in:\n%s", want, body)
		}
	}
	balanced(t, body)
}

func TestRenderDocumentCanonCards(t *testing.T) {
	markdown := `# Study

## 1. Problem Definition & Motivation
Context here.

## 2. Research Questions & Objectives
Questions here.

### 2.1 Sub-question
Stays inside the card.

## 3. Baseline & Prior State Analysis
Prior work.

## 4. Experimental Methodology & Architecture
Method.

## 5. Empirical Results & Measurements
Results.

## 6. Analysis & Synthesis
Discussion.
`
	body := render(t, markdown, nil)

	for index := 1; index <= 6; index++ {
		want := `<div class="study-card" data-canon="` + itoa(index) + `"`
		if !strings.Contains(body, want) {
			t.Errorf("canon part %d not wrapped: missing %q in:\n%s", index, want, body)
		}
	}
	if got := strings.Count(body, `class="study-card"`); got != 6 {
		t.Errorf("want 6 study cards, got %d in:\n%s", got, body)
	}
	if !strings.Contains(body, "data-canon-label=\"Experimental Methodology &amp; Architecture\"") {
		t.Errorf("canon label was not escaped or not emitted:\n%s", body)
	}
	// The H3 subsection must live inside the H2 card, so its heading still
	// renders but opens no card of its own.
	if strings.Contains(body, `data-canon="2" data-canon-label="Research Questions &amp; Objectives"><h2 id="2-research-questions--objectives">`) == false {
		if !strings.Contains(body, `<h2 id="2-research-questions--objectives">`) {
			t.Errorf("canon heading lost its auto id:\n%s", body)
		}
	}
	balanced(t, body)
}

func TestRenderDocumentCanonDisabled(t *testing.T) {
	body, _, err := renderDocument([]byte("## 1. Problem Definition & Motivation\nText.\n"), nil, false)
	if err != nil {
		t.Fatalf("renderDocument: %v", err)
	}
	if strings.Contains(body, ClassStudyCard) {
		t.Errorf("DisableCanon must leave headings unwrapped, got:\n%s", body)
	}
}

func TestRenderDocumentNonCanonHeadingIsNotWrapped(t *testing.T) {
	body := render(t, "## Appendices\nText.\n", nil)

	if strings.Contains(body, ClassStudyCard) {
		t.Errorf("a heading outside the canon must not be wrapped, got:\n%s", body)
	}
	if !strings.Contains(body, "<h2") {
		t.Errorf("plain heading was lost:\n%s", body)
	}
}

func TestRenderDocumentAlertCallout(t *testing.T) {
	markdown := "## 1. Problem Definition & Motivation\n\n" +
		"> [!WARNING] Check the boundary\n" +
		"> The fallback gate is required.\n\n" +
		"## 2. Research Questions & Objectives\n\nAfter the callout.\n"

	body := render(t, markdown, nil)

	for _, want := range []string{
		`<div class="callout callout-warn">`,
		"<strong>WARNING:</strong> Check the boundary",
		"The fallback gate is required.",
		"<h2",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("alert callout missing %q in:\n%s", want, body)
		}
	}
	balanced(t, body)
	// The regression that commit 982da4a fixed: content after an alert keeps
	// parsing as Markdown instead of being swallowed into raw HTML.
	if !strings.Contains(body, "After the callout.") {
		t.Errorf("content after the callout was lost:\n%s", body)
	}
	if strings.Contains(body, "[!WARNING]") {
		t.Errorf("alert marker leaked into the output:\n%s", body)
	}
}

func TestRenderDocumentAlertExampleInFenceIsPreserved(t *testing.T) {
	markdown := "- **Alerts**:\n" +
		"  ```markdown\n" +
		"  > [!NOTE]\n" +
		"  > This is a documented example.\n" +
		"  ```\n"

	body := render(t, markdown, nil)

	if strings.Contains(body, ClassCallout) {
		t.Errorf("an alert shown inside a fence must stay literal, got:\n%s", body)
	}
	if !strings.Contains(body, "[!NOTE]") {
		t.Errorf("the fenced example was altered:\n%s", body)
	}
	balanced(t, body)
}

func TestRenderDocumentIndentedAlertStaysBlockquote(t *testing.T) {
	markdown := "- item\n  > [!WARNING]\n  > nested\n"

	body := render(t, markdown, nil)

	if strings.Contains(body, ClassCallout) {
		t.Errorf("an indented alert must not be lifted out of its list item, got:\n%s", body)
	}
}

func TestRenderDocumentUnknownAlertIsLeftAlone(t *testing.T) {
	body := render(t, "> [!UNKNOWN]\n> Body.\n", nil)

	if strings.Contains(body, ClassCallout) {
		t.Errorf("an unknown marker must stay a blockquote, got:\n%s", body)
	}
	if !strings.Contains(body, "<blockquote>") {
		t.Errorf("unknown marker blockquote was lost:\n%s", body)
	}
}

func TestRenderDocumentLinkNormalization(t *testing.T) {
	links := map[string]string{
		"docs/ARCHITECTURE.md": "docs/architecture.html",
		"README.md":            "index.html",
	}
	markdown := "[architecture](docs/ARCHITECTURE.md#compilation-stages) " +
		"[overview](../README.md) " +
		"[upstream](https://example.com/spec.md) " +
		"[anchor](#local) " +
		"[figure](sample-figure.jpg)\n"

	body := render(t, markdown, links)

	for _, want := range []string{
		`href="docs/architecture.html#compilation-stages"`,
		`href="https://example.com/spec.md"`,
		`href="#local"`,
		`href="sample-figure.jpg"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("link rewrite missing %q in:\n%s", want, body)
		}
	}
	// A "../" prefix still resolves through the suffix fallback.
	if !strings.Contains(body, `href="index.html"`) {
		t.Errorf("../README.md did not resolve to the index target:\n%s", body)
	}
	if strings.Contains(body, `.md#`) {
		t.Errorf("a .md destination survived normalization:\n%s", body)
	}
}

func TestRenderDocumentFrontmatterTitle(t *testing.T) {
	body, title, err := renderDocument([]byte("---\ntitle: \"Latency Study\"\ntags: [latency]\n---\n\n# Heading Title\n\nBody.\n"), nil, true)
	if err != nil {
		t.Fatalf("renderDocument: %v", err)
	}
	if title != "Latency Study" {
		t.Errorf("want frontmatter title %q, got %q", "Latency Study", title)
	}
	if strings.Contains(body, "---") || strings.Contains(body, "tags:") {
		t.Errorf("frontmatter leaked into the body:\n%s", body)
	}
}

func TestRenderDocumentHeadingTitleFallback(t *testing.T) {
	_, title, err := renderDocument([]byte("# Fallback Title\n\nBody.\n"), nil, true)
	if err != nil {
		t.Fatalf("renderDocument: %v", err)
	}
	if title != "Fallback Title" {
		t.Errorf("want heading title, got %q", title)
	}
}

func TestCompileEndToEnd(t *testing.T) {
	source := t.TempDir()
	output := filepath.Join(t.TempDir(), "dist-portal")

	write(t, filepath.Join(source, "README.md"), "# Portal\n\n[Study](docs/Study%20One.md)\n")
	write(t, filepath.Join(source, "docs", "Study One.md"),
		"## 1. Problem Definition & Motivation\n\n| A | B |\n|---|---|\n| 1 | 2 |\n")

	result, err := Compile(Options{SourceDir: source, OutputDir: output})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(result.Documents) != 2 {
		t.Fatalf("want 2 documents, got %d: %+v", len(result.Documents), result.Documents)
	}

	index := read(t, filepath.Join(output, "index.html"))
	if !strings.Contains(index, "<h1") {
		t.Errorf("index.html has no rendered heading:\n%s", index)
	}
	if !strings.Contains(index, `href="docs/study-one.html"`) {
		t.Errorf("README link was not normalized to the compiled target:\n%s", index)
	}

	study := read(t, filepath.Join(output, "docs", "study-one.html"))
	for _, want := range []string{ClassStudyCard, ClassTableWrap, ClassDataTable} {
		if !strings.Contains(study, want) {
			t.Errorf("compiled study missing %q:\n%s", want, study)
		}
	}

	bySource := map[string]Document{}
	for _, document := range result.Documents {
		bySource[document.Source] = document
	}
	if got := bySource["README.md"].Target; got != "index.html" {
		t.Errorf("README.md target = %q, want index.html", got)
	}
	if got := bySource["docs/Study One.md"].Target; got != "docs/study-one.html" {
		t.Errorf("Study One target = %q, want docs/study-one.html", got)
	}
}

func TestCompileTargetOverrideAndShell(t *testing.T) {
	source := t.TempDir()
	output := t.TempDir()
	write(t, filepath.Join(source, "notes.md"), "# Notes\n\nBody.\n")

	shell := "<html><head><title>{{title}} :: {{site_title}}</title></head><body>{{content}}</body></html>"
	result, err := Compile(Options{
		SourceDir: source,
		OutputDir: output,
		Title:     "Lab Portal",
		Targets:   map[string]string{"notes.md": "pages/index.html"},
		Shell:     shell,
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got := result.Documents[0].Target; got != "pages/index.html" {
		t.Fatalf("target override ignored, got %q", got)
	}

	page := read(t, filepath.Join(output, "pages", "index.html"))
	if !strings.Contains(page, "<title>Notes :: Lab Portal</title>") {
		t.Errorf("shell placeholders were not substituted:\n%s", page)
	}
	if strings.Contains(page, "style.css") {
		t.Errorf("a caller shell should replace the built-in shell:\n%s", page)
	}
}

func TestCompileRejectsEmptySource(t *testing.T) {
	if _, err := Compile(Options{SourceDir: t.TempDir(), OutputDir: t.TempDir()}); err == nil {
		t.Fatal("want an error for a corpus with no Markdown files")
	}
}

func TestCompileRejectsMissingSource(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	if _, err := Compile(Options{SourceDir: missing, OutputDir: t.TempDir()}); err == nil {
		t.Fatal("want an error for a missing source directory")
	}
}

func TestCompileRejectsMissingOutput(t *testing.T) {
	source := t.TempDir()
	write(t, filepath.Join(source, "a.md"), "# A\n")
	if _, err := Compile(Options{SourceDir: source}); err == nil {
		t.Fatal("want an error for a missing output directory")
	}
}

func TestCompileSkipsOutputDirectory(t *testing.T) {
	source := t.TempDir()
	output := filepath.Join(source, "dist-portal")
	write(t, filepath.Join(source, "a.md"), "# A\n")
	write(t, filepath.Join(output, "stale.md"), "# Stale\n")

	result, err := Compile(Options{SourceDir: source, OutputDir: output})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(result.Documents) != 1 || result.Documents[0].Source != "a.md" {
		t.Fatalf("output directory was walked: %+v", result.Documents)
	}
}

func TestClassifyCanon(t *testing.T) {
	cases := []struct {
		heading string
		index   int
	}{
		{"1. Problem Definition & Motivation", 1},
		{"Motivations", 1},
		{"2. Research Questions & Objectives", 2},
		{"3. Baseline & Prior State Analysis", 3},
		{"Prior Art", 3},
		{"4. Experimental Methodology & Architecture", 4},
		{"5. Empirical Results & Measurements", 5},
		{"Benchmarks", 5},
		{"6. Analysis & Synthesis", 6},
		{"Appendices", 0},
		{"Repository Layout", 0},
	}
	for _, tc := range cases {
		part, ok := classifyCanon(tc.heading)
		if tc.index == 0 {
			if ok {
				t.Errorf("%q should not classify, got part %d", tc.heading, part.index)
			}
			continue
		}
		if !ok || part.index != tc.index {
			t.Errorf("%q classified as (%d, %v), want part %d", tc.heading, part.index, ok, tc.index)
		}
	}
}

func TestTargetName(t *testing.T) {
	cases := map[string]string{
		"README.md":            "index.html",
		"index.md":             "index.html",
		"docs/ARCHITECTURE.md": "docs/architecture.html",
		"docs/Study One.md":    "docs/study-one.html",
		"Design System.md":     "design-system.html",
		"weird__name!!.md":     "weird-name.html",
	}
	for source, want := range cases {
		if got := targetName(source); got != want {
			t.Errorf("targetName(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestStripHeadingNumber(t *testing.T) {
	cases := map[string]string{
		"1. Problem":     "Problem",
		"2) Objectives":  "Objectives",
		"03 Methodology": "Methodology",
		"Methodology":    "Methodology",
		"2024 Results":   "Results",
		"Results & Bias": "Results & Bias",
	}
	for heading, want := range cases {
		if got := stripHeadingNumber(heading); got != want {
			t.Errorf("stripHeadingNumber(%q) = %q, want %q", heading, got, want)
		}
	}
}

// itoa keeps the test free of an extra import for a single use.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}
