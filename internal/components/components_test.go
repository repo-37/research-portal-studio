package components

import (
	"strings"
	"testing"
)

// TestComponentsRender renders every vault entry and asserts the fragment is
// the shape the contract promises: required props present, optional blocks
// behaving both ways, no template syntax surviving, and caller markup treated
// according to its declared escaping.
func TestComponentsRender(t *testing.T) {
	cases := []struct {
		label     string
		component string
		props     map[string]string
		want      []string
		unwanted  []string
	}{
		{
			label:     "with source",
			component: "thesis-card",
			props: map[string]string{
				"title":    "Low-light SLAM drift",
				"thesis":   "Fusion beats single-modality tracking below 5 lux.",
				"evidence": "ATE 0.11 m against 0.28 m baseline, 40 runs.",
				"source":   "Benchmarks, table 3.",
			},
			want: []string{
				`<section class="thesis-card"`,
				"<h2 class=\"thesis-card-title\">Low-light SLAM drift</h2>",
				"Fusion beats single-modality tracking below 5 lux.",
				"ATE 0.11 m against 0.28 m baseline, 40 runs.",
				`<footer class="thesis-card-source">Benchmarks, table 3.</footer>`,
			},
			unwanted: []string{"{{"},
		},
		{
			// The source prop is optional: no citation means no footer.
			label:     "without source",
			component: "thesis-card",
			props: map[string]string{
				"title":    "Table layout",
				"thesis":   "Dense tables beat card grids for parameter sweeps.",
				"evidence": "14 of 16 readers scanned rows first.",
			},
			want:     []string{`<section class="thesis-card"`, "14 of 16 readers scanned rows first."},
			unwanted: []string{"{{", "thesis-card-source"},
		},
		{
			label:     "metric delta",
			component: "metric_delta",
			props: map[string]string{
				"label":     "ATE",
				"value":     "0.11 m",
				"delta":     "minus 61 percent",
				"direction": "down",
				"context":   "Against the 2026-10 baseline.",
			},
			want: []string{
				`<dl class="metric-delta metric-delta-down">`,
				`<dt class="metric-delta-label">ATE</dt>`,
				`<dd class="metric-delta-value">0.11 m</dd>`,
				`<dd class="metric-delta-change">minus 61 percent</dd>`,
				`<dd class="metric-delta-context">Against the 2026-10 baseline.</dd>`,
			},
			unwanted: []string{"{{"},
		},
		{
			label:     "full shell",
			component: "shell_3_zone",
			props: map[string]string{
				"title":     "Sensor fusion under drift",
				"kicker":    "SLAM study",
				"content":   "<p>Compiled body.</p>",
				"sidebar":   `<a href="#motivations">Motivations</a>`,
				"inspector": `<h2>Outline</h2>`,
				"tokens":    "--sidebar-w: 270px; --content-w: 760px;",
			},
			want: []string{
				`<div class="shell shell-3-zone">`,
				`<style>:root { --sidebar-w: 270px; --content-w: 760px; }</style>`,
				`<p class="zone-kicker">SLAM study</p>`,
				`<h1 class="zone-title">Sensor fusion under drift</h1>`,
				`<a href="#motivations">Motivations</a>`,
				"<p>Compiled body.</p>",
				`<h2>Outline</h2>`,
			},
			unwanted: []string{"{{"},
		},
		{
			// A bare shell still renders: the inspector and kicker zones drop out.
			label:     "minimal shell",
			component: "shell_3_zone",
			props: map[string]string{
				"title":   "Only body",
				"content": "<p>Body.</p>",
				"sidebar": "<nav>Nav</nav>",
			},
			want:     []string{`<div class="shell shell-3-zone">`, "<nav>Nav</nav>", "<p>Body.</p>"},
			unwanted: []string{"{{", "zone-inspector", "zone-kicker", "<style>"},
		},
	}

	for _, test := range cases {
		t.Run(test.label, func(t *testing.T) {
			got, err := Render(test.component, test.props)
			if err != nil {
				t.Fatalf("Render(%q) error: %v", test.component, err)
			}
			for _, want := range test.want {
				if !strings.Contains(got, want) {
					t.Errorf("Render(%q) missing %q\nfragment:\n%s", test.component, want, got)
				}
			}
			for _, unwanted := range test.unwanted {
				if strings.Contains(got, unwanted) {
					t.Errorf("Render(%q) contains unwanted %q\nfragment:\n%s", test.component, unwanted, got)
				}
			}
		})
	}
}

// TestRenderEscapesTextAndPassesMarkup checks the escape boundary: a text prop
// holding markup is inert, a Markup prop is emitted as authored.
func TestRenderEscapesTextAndPassesMarkup(t *testing.T) {
	got, err := Render("thesis-card", map[string]string{
		"title":    `<script>alert("title")</script>`,
		"thesis":   "A claim.",
		"evidence": "One run.",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(got, "<script>") {
		t.Errorf("text prop was not escaped:\n%s", got)
	}
	if !strings.Contains(got, "&lt;script&gt;") {
		t.Errorf("escaped title missing from output:\n%s", got)
	}

	got, err = Render("shell-3-zone", map[string]string{
		"title":   "Body",
		"content": "<p>Trusted <em>markup</em>.</p>",
		"sidebar": "<nav>Nav</nav>",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(got, "<p>Trusted <em>markup</em>.</p>") {
		t.Errorf("markup prop was escaped:\n%s", got)
	}
}

// TestRenderRejectsBadCalls covers the three failure modes a caller can cause:
// an unknown name, a missing required prop, and an enumerated prop out of set.
func TestRenderRejectsBadCalls(t *testing.T) {
	cases := []struct {
		name      string
		component string
		props     map[string]string
		wantErr   string
	}{
		{
			name:      "unknown component",
			component: "callout",
			props:     map[string]string{},
			wantErr:   `unknown component "callout"`,
		},
		{
			name:      "missing required prop",
			component: "metric_delta",
			props: map[string]string{
				"label":     "ATE",
				"value":     "0.11 m",
				"direction": "down",
			},
			wantErr: `metric-delta needs prop "delta"`,
		},
		{
			name:      "direction out of set",
			component: "metric-delta",
			props: map[string]string{
				"label":     "ATE",
				"value":     "0.11 m",
				"delta":     "0.03 m",
				"direction": "sideways",
			},
			wantErr: `prop "direction" must be one of up, down, flat`,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := Render(test.component, test.props)
			if err == nil {
				t.Fatalf("Render(%q) returned no error, got %q", test.component, got)
			}
			if !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, test.wantErr)
			}
			if got != "" {
				t.Errorf("failed Render returned output %q, want empty", got)
			}
		})
	}
}

// TestSpecAcceptsToolSpelling pins the underscore spelling MCP tool names use.
func TestSpecAcceptsToolSpelling(t *testing.T) {
	for _, tool := range []string{"thesis_card", "metric_delta", "shell_3_zone"} {
		if _, ok := Spec(tool); !ok {
			t.Errorf("Spec(%q) did not resolve", tool)
		}
	}
	if _, ok := Spec("missing"); ok {
		t.Errorf("Spec(\"missing\") resolved, want not found")
	}
}

// TestCatalogMatchesVault keeps the index and the embedded files in step: a
// catalog entry with no file is a broken binary, an orphan file is dead weight.
func TestCatalogMatchesVault(t *testing.T) {
	listed := map[string]bool{ThemeFile: true}
	for _, component := range List() {
		listed[component.File] = true
		raw, err := vault.ReadFile(component.File)
		if err != nil {
			t.Errorf("catalog entry %q has no embedded file: %v", component.Name, err)
			continue
		}
		if len(strings.TrimSpace(string(raw))) == 0 {
			t.Errorf("embedded file %q is empty", component.File)
		}
	}

	entries, err := vault.ReadDir(".")
	if err != nil {
		t.Fatalf("read vault: %v", err)
	}
	for _, entry := range entries {
		if !listed[entry.Name()] && !entry.IsDir() {
			t.Errorf("vault file %q is not in the catalog", entry.Name())
		}
	}

	if names := List(); len(names) != 10 {
		t.Errorf("catalog holds %d components, want 10", len(names))
	}
	for i := 1; i < len(List()); i++ {
		if List()[i-1].Name >= List()[i].Name {
			t.Errorf("catalog is not name-sorted at %q", List()[i].Name)
		}
	}
}

// TestThemeDocument checks the embedded theme carries the tokens the fragments
// read: a selected density with its padding set, and the three zone widths.
func TestThemeDocument(t *testing.T) {
	theme, err := Theme()
	if err != nil {
		t.Fatalf("Theme: %v", err)
	}

	spacing, ok := theme["spacingScale"].(map[string]any)
	if !ok {
		t.Fatalf("theme has no spacingScale object: %v", theme["spacingScale"])
	}
	choice, _ := spacing["choice"].(string)
	options, ok := spacing["options"].(map[string]any)
	if !ok {
		t.Fatalf("theme has no spacingScale.options object")
	}
	selected, ok := options[choice].(map[string]any)
	if !ok {
		t.Fatalf("density choice %q has no option set", choice)
	}
	if selected["paddingSection"] == nil || selected["paddingCard"] == nil {
		t.Errorf("density %q is missing section or card padding", choice)
	}

	layout, ok := theme["layout"].(map[string]any)
	if !ok {
		t.Fatalf("theme has no layout object")
	}
	for _, key := range []string{"maxWidth", "sidebarWidth", "inspectorWidth", "contentWidth"} {
		if layout[key] == nil || layout[key] == "" {
			t.Errorf("layout.%s is not set", key)
		}
	}

	typography, ok := theme["typography"].(map[string]any)
	if !ok {
		t.Fatalf("theme has no typography object")
	}
	for _, key := range []string{"fontSerif", "fontSans", "fontMono", "baseFontSize"} {
		if typography[key] == nil || typography[key] == "" {
			t.Errorf("typography.%s is not set", key)
		}
	}
}

// TestInterpolateRejectsTemplateDefects covers the two malformed templates an
// author can write: an undeclared placeholder and an unclosed block.
func TestInterpolateRejectsTemplateDefects(t *testing.T) {
	cases := map[string]string{
		"undeclared placeholder": "<p>{{ghost}}</p>",
		"unclosed block":         "<p>{{?note}}text</p>",
		"unterminated brace":     "<p>{{title</p>",
	}
	for name, template := range cases {
		t.Run(name, func(t *testing.T) {
			if got, err := interpolate(template, map[string]string{"title": "x"}); err == nil {
				t.Fatalf("interpolate returned %q and no error", got)
			}
		})
	}
}
