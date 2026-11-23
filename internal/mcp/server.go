// Package mcp serves the portal design system to a coding agent over stdio.
//
// It speaks JSON-RPC 2.0 with newline-delimited frames, the framing every MCP
// client uses for a stdio transport, and it exposes five tools:
//
//	list_components      names of every component in the vault
//	get_component_spec   one component's parameters and template contract
//	render_component     JIT HTML snippet for inline pasting into a study
//	get_theme            the active portal theme document
//	set_theme            merge a patch into the theme and persist it
//
// The protocol lives here and the design system lives behind Backend, so the
// server can be tested without touching disk and a future internal/components
// package can replace FileBackend without a protocol change. See
// docs/dev/ARCHITECTURE.md section 3 and docs/usage/THEME_CONFIGURATION.md
// section 4.
package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
)

// ProtocolVersion is the MCP revision this server implements.
const ProtocolVersion = "2024-11-05"

// Version is advertised in initialize.serverInfo.
const Version = "0.2.0"

// DefaultThemePath is the project file the theme tools read and write.
// docs/usage/THEME_CONFIGURATION.md section 1.
const DefaultThemePath = "portal.theme.json"

// JSON-RPC 2.0 error codes.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
)

// ---------------------------------------------------------------------------
// wire envelopes
// ---------------------------------------------------------------------------

// Request is one JSON-RPC 2.0 request frame.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Error is the JSON-RPC 2.0 error object.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s", e.Code, e.Message) }

// Response is one JSON-RPC 2.0 response frame. ID is emitted even when null,
// because a parse error has no id to echo.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// content is one MCP content block.
type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// toolResult is the MCP call envelope returned by a successful tools/call.
type toolResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

// textResult wraps text in the MCP content envelope.
func textResult(text string) toolResult {
	return toolResult{Content: []content{{Type: "text", Text: text}}}
}

// errorResult reports a tool-level failure, the MCP convention for a call that
// parsed but could not be carried out.
func errorResult(text string) toolResult {
	return toolResult{Content: []content{{Type: "text", Text: text}}, IsError: true}
}

// ---------------------------------------------------------------------------
// design system contracts
// ---------------------------------------------------------------------------

// Param documents one component parameter.
type Param struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// ComponentSpec is one entry of the component vault: what it is called, what
// it takes, and the template its props are interpolated into.
type ComponentSpec struct {
	Name     string  `json:"name"`
	Summary  string  `json:"summary"`
	Params   []Param `json:"params"`
	Template string  `json:"template"`
}

// Backend is the narrow surface the server needs from the design system.
// FileBackend implements it over portal.theme.json and the built-in catalog.
type Backend interface {
	// Components returns the vault in stable name order.
	Components() []ComponentSpec
	// Spec looks a component up by name, accepting the underscore spelling
	// agents receive from tool names.
	Spec(name string) (ComponentSpec, bool)
	// Render interpolates args into the component template.
	Render(name string, args map[string]string) string
	// LoadTheme returns the active theme. found is false when the file is
	// absent and the built-in default is in force.
	LoadTheme() (theme map[string]any, found bool, err error)
	// SaveTheme merges patch into the active theme and persists it.
	SaveTheme(patch map[string]any) (map[string]any, error)
}

// FileBackend is the Backend the portal binary uses: a component catalog held
// in memory and a theme document on disk.
type FileBackend struct {
	path    string
	catalog []ComponentSpec
}

// NewFileBackend returns a backend reading and writing themePath. A missing
// theme file is not an error: LoadTheme then returns the built-in default.
func NewFileBackend(themePath string) *FileBackend {
	if themePath == "" {
		themePath = DefaultThemePath
	}
	return &FileBackend{path: themePath, catalog: DefaultCatalog()}
}

// ThemePath is the file the backend read and wrote.
func (b *FileBackend) ThemePath() string { return b.path }

// Components implements Backend.
func (b *FileBackend) Components() []ComponentSpec {
	out := make([]ComponentSpec, len(b.catalog))
	copy(out, b.catalog)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Spec implements Backend.
func (b *FileBackend) Spec(name string) (ComponentSpec, bool) {
	name = normalizeName(name)
	for _, spec := range b.catalog {
		if spec.Name == name {
			return spec, true
		}
	}
	return ComponentSpec{}, false
}

// Render implements Backend.
func (b *FileBackend) Render(name string, args map[string]string) string {
	spec, ok := b.Spec(name)
	if !ok {
		return ""
	}
	return RenderSpec(spec, args)
}

// LoadTheme implements Backend.
func (b *FileBackend) LoadTheme() (map[string]any, bool, error) {
	raw, err := os.ReadFile(b.path)
	if errors.Is(err, fs.ErrNotExist) {
		return defaultThemeDocument(), false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read theme %s: %w", b.path, err)
	}
	theme := defaultThemeDocument()
	if err := json.Unmarshal(raw, &theme); err != nil {
		return nil, true, fmt.Errorf("parse theme %s: %w", b.path, err)
	}
	return theme, true, nil
}

// SaveTheme implements Backend.
func (b *FileBackend) SaveTheme(patch map[string]any) (map[string]any, error) {
	theme, _, err := b.LoadTheme()
	if err != nil {
		return nil, err
	}
	merged, err := MergeTheme(theme, patch)
	if err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode theme: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(b.path, raw, 0o644); err != nil {
		return nil, fmt.Errorf("write theme %s: %w", b.path, err)
	}
	return merged, nil
}

// ---------------------------------------------------------------------------
// theme document
// ---------------------------------------------------------------------------

// densityPresets are the three spacing scales shipped with the design system,
// and the only values set_theme accepts. docs/usage/THEME_CONFIGURATION.md
// section 2.
var densityPresets = map[string]map[string]string{
	"dense": {
		"paddingSection": "1rem",
		"paddingCard":    "0.75rem",
		"gapGrid":        "0.5rem",
		"marginBlock":    "0.75rem",
	},
	"compact": {
		"paddingSection": "1.5rem",
		"paddingCard":    "1rem",
		"gapGrid":        "1rem",
		"marginBlock":    "1.25rem",
	},
	"comfortable": {
		"paddingSection": "2.5rem",
		"paddingCard":    "1.5rem",
		"gapGrid":        "1.5rem",
		"marginBlock":    "2rem",
	},
}

// defaultThemeDocument mirrors internal/components/theme.json so the binary
// needs no data file when a project has no portal.theme.json.
func defaultThemeDocument() map[string]any {
	options := make(map[string]any, len(densityPresets))
	for name, preset := range densityPresets {
		options[name] = anyMap(preset)
	}
	return map[string]any{
		"theme":   "monograph-default",
		"density": "compact",
		"typography": map[string]any{
			"fontSerif":    "Tinos, 'Times New Roman', serif",
			"fontSans":     "Arimo, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
			"fontMono":     "Cousine, 'SF Mono', Menlo, Consolas, monospace",
			"baseFontSize": "15px",
			"lineHeight":   "1.6",
		},
		"layout": map[string]any{
			"maxWidth":       "1440px",
			"sidebarWidth":   "270px",
			"inspectorWidth": "320px",
			"contentWidth":   "760px",
			"radius":         "2px",
			"borderWidth":    "1px",
		},
		"spacingScale": map[string]any{
			"choice":  "compact",
			"options": options,
		},
	}
}

func anyMap(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// presetsOf reads the available spacing presets from either document shape:
// spacingScale.options (the shipped file) or spacingScale directly (the shape
// docs/usage/THEME_CONFIGURATION.md section 1 prints).
func presetsOf(theme map[string]any) map[string]any {
	scale, ok := theme["spacingScale"].(map[string]any)
	if !ok {
		return nil
	}
	if options, ok := scale["options"].(map[string]any); ok {
		return options
	}
	presets := map[string]any{}
	for name, value := range scale {
		if _, isMap := value.(map[string]any); isMap {
			presets[name] = value
		}
	}
	return presets
}

// MergeTheme applies patch to theme and validates the result. Patch keys are
// "density", "theme", "typography.<key>" and "layout.<key>".
func MergeTheme(theme, patch map[string]any) (map[string]any, error) {
	if theme == nil {
		theme = defaultThemeDocument()
	}
	merged := deepCopy(theme)

	for key, value := range patch {
		switch {
		case key == "density":
			name, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("density must be a string")
			}
			if _, ok := presetsOf(merged)[name]; !ok {
				return nil, fmt.Errorf("unknown density %q, want dense, compact or comfortable", name)
			}
			merged["density"] = name
			if scale, ok := merged["spacingScale"].(map[string]any); ok {
				if _, hasChoice := scale["choice"]; hasChoice {
					scale["choice"] = name
				}
			}
		case key == "theme":
			name, ok := value.(string)
			if !ok || strings.TrimSpace(name) == "" {
				return nil, fmt.Errorf("theme must be a non-empty string")
			}
			merged["theme"] = name
		case strings.HasPrefix(key, "typography."), strings.HasPrefix(key, "layout."):
			section, field, _ := strings.Cut(key, ".")
			text, ok := value.(string)
			if !ok || strings.TrimSpace(text) == "" {
				return nil, fmt.Errorf("%s must be a non-empty string", key)
			}
			target, ok := merged[section].(map[string]any)
			if !ok {
				target = map[string]any{}
				merged[section] = target
			}
			target[field] = text
		default:
			return nil, fmt.Errorf("unknown theme field %q", key)
		}
	}
	return merged, nil
}

func deepCopy(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch typed := v.(type) {
		case map[string]any:
			out[k] = deepCopy(typed)
		default:
			out[k] = v
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// component catalog and rendering
// ---------------------------------------------------------------------------

// DefaultCatalog mirrors the wrappers internal/compiler emits, documented in
// docs/dev/ARCHITECTURE.md section 2.
func DefaultCatalog() []ComponentSpec {
	return []ComponentSpec{
		{
			Name:    "thesis-card",
			Summary: "Opens a study with its one-sentence claim and the evidence that carries it.",
			Params: []Param{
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
			Params: []Param{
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
			Params: []Param{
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
			Params: []Param{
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
			Params: []Param{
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
			Params: []Param{
				{Name: "id", Type: "string", Required: true, Description: "DOM element id."},
				{Name: "title", Type: "string", Required: true, Description: "Drawer header title."},
				{Name: "content", Type: "string", Required: true, Description: "Drawer body contents."},
			},
			Template: `<aside class="mobile-sheet" id="{{id}}"><div class="mobile-sheet-drawer"><h2>{{title}}</h2><div class="mobile-sheet-body">{{content}}</div></div></aside>`,
		},
		{
			Name:    "callout",
			Summary: "Monograph semantic callout for NOTE, WARNING and IMPORTANT alerts.",
			Params: []Param{
				{Name: "kind", Type: "NOTE|WARNING|IMPORTANT", Required: true, Description: "Callout severity."},
				{Name: "body", Type: "string", Required: true, Description: "Inner HTML or text."},
			},
			Template: `<aside class="callout callout-{{kind}}">{{body}}</aside>`,
		},
		{
			Name:    "data-table",
			Summary: "Responsive table wrapper that preserves horizontal scroll on mobile.",
			Params: []Param{
				{Name: "body", Type: "string", Required: true, Description: "Table markup."},
			},
			Template: `<div class="table-wrap"><table class="data-table">{{body}}</table></div>`,
		},
		{
			Name:    "mermaid-frame",
			Summary: "Diagram frame around a Mermaid source block.",
			Params: []Param{
				{Name: "source", Type: "string", Required: true, Description: "Mermaid diagram source."},
			},
			Template: `<div class="mermaid-frame"><pre class="mermaid">{{source}}</pre></div>`,
		},
		{
			Name:    "ascii-frame",
			Summary: "Monospace frame for UTF-8 box drawings.",
			Params: []Param{
				{Name: "body", Type: "string", Required: true, Description: "ASCII art."},
			},
			Template: `<div class="ascii-frame"><pre><code class="ascii-art">{{body}}</code></pre></div>`,
		},
		{
			Name:    "study-card",
			Summary: "Canonical scientific section container.",
			Params: []Param{
				{Name: "title", Type: "string", Required: false, Description: "Optional section heading."},
				{Name: "body", Type: "string", Required: true, Description: "Section body."},
			},
			Template: `<section class="study-card"><h2>{{title}}</h2>{{body}}</section>`,
		},
	}
}

// RenderSpec interpolates args into spec.Template. Substituted values are the
// caller's markup and pass through unescaped, matching the tool's purpose:
// pasting the snippet into a study source file.
func RenderSpec(spec ComponentSpec, args map[string]string) string {
	out := spec.Template
	for _, param := range spec.Params {
		value := args[param.Name]
		if value == "" {
			value = args[strings.ReplaceAll(param.Name, "-", "_")]
		}
		if param.Name == "kind" {
			value = strings.ToLower(value)
		}
		out = strings.ReplaceAll(out, "{{"+param.Name+"}}", value)
	}
	return out
}

// MissingParams names the required parameters the call did not supply.
func MissingParams(spec ComponentSpec, args map[string]string) []string {
	var missing []string
	for _, param := range spec.Params {
		if !param.Required {
			continue
		}
		if strings.TrimSpace(args[param.Name]) == "" {
			missing = append(missing, param.Name)
		}
	}
	return missing
}

// normalizeName accepts both spellings an agent may send: thesis-card and
// thesis_card name the same component.
func normalizeName(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "_", "-")
}

// toolName is the per-component render tool name, e.g. render_callout.
func toolName(component string) string {
	return "render_" + strings.ReplaceAll(component, "-", "_")
}

// ---------------------------------------------------------------------------
// server
// ---------------------------------------------------------------------------

// Server answers MCP frames against one Backend.
type Server struct {
	backend Backend
	out     io.Writer
	errOut  io.Writer
	version string
}

// NewServer returns a server writing responses to out and diagnostics to
// errOut. A nil backend falls back to the built-in catalog.
func NewServer(out, errOut io.Writer, backend Backend) *Server {
	if backend == nil {
		backend = NewFileBackend(DefaultThemePath)
	}
	return &Server{backend: backend, out: out, errOut: errOut, version: Version}
}

// ServeStdio runs the JSON-RPC loop until in reaches io.EOF. Diagnostics go to
// errOut, never to out: stdout carries frames only, because a stray log line
// corrupts the transport for the client.
func ServeStdio(in io.Reader, out, errOut io.Writer, backend Backend) error {
	return NewServer(out, errOut, backend).Serve(in)
}

// Serve reads newline-delimited frames until the reader closes.
func (s *Server) Serve(in io.Reader) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !s.HandleFrame([]byte(line)) {
			return fmt.Errorf("mcp: response stream closed")
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("mcp: read frame: %w", err)
	}
	return nil
}

// HandleFrame decodes one frame and answers it. It reports whether the stream
// may continue, so a caller can stop on a write failure.
func (s *Server) HandleFrame(raw []byte) bool {
	trimmed := strings.TrimSpace(string(raw))

	// A batch is a JSON array of requests answered by an array of responses.
	if strings.HasPrefix(trimmed, "[") {
		var batch []Request
		if err := json.Unmarshal([]byte(trimmed), &batch); err != nil {
			return s.write(Response{JSONRPC: "2.0", Error: &Error{Code: CodeParseError, Message: "parse error: " + err.Error()}})
		}
		if len(batch) == 0 {
			return s.write(Response{JSONRPC: "2.0", Error: &Error{Code: CodeInvalidRequest, Message: "empty batch"}})
		}
		responses := make([]Response, 0, len(batch))
		for _, request := range batch {
			if response, ok := s.answer(request); ok {
				responses = append(responses, response)
			}
		}
		if len(responses) == 0 {
			return true
		}
		return s.writeJSON(responses)
	}

	var request Request
	if err := json.Unmarshal([]byte(trimmed), &request); err != nil {
		return s.write(Response{JSONRPC: "2.0", Error: &Error{Code: CodeParseError, Message: "parse error: " + err.Error()}})
	}
	response, ok := s.answer(request)
	if !ok {
		return true
	}
	return s.write(response)
}

// answer routes one request. ok is false when the frame was a notification and
// takes no reply.
func (s *Server) answer(request Request) (Response, bool) {
	if isNotification(request) {
		return Response{}, false
	}
	if request.JSONRPC != "" && request.JSONRPC != "2.0" {
		return Response{JSONRPC: "2.0", ID: request.ID, Error: &Error{Code: CodeInvalidRequest, Message: "jsonrpc must be \"2.0\""}}, true
	}

	result, rpcErr := s.dispatch(request)
	return Response{JSONRPC: "2.0", ID: request.ID, Result: result, Error: rpcErr}, true
}

// isNotification reports whether a frame carries no id and so expects no reply.
func isNotification(request Request) bool {
	if len(request.ID) == 0 {
		return true
	}
	id := strings.TrimSpace(string(request.ID))
	return id == "" || id == "null"
}

// dispatch routes a method to its handler.
func (s *Server) dispatch(request Request) (any, *Error) {
	switch request.Method {
	case "initialize":
		return s.initialize(), nil
	case "notifications/initialized", "initialized", "notifications/cancelled":
		return map[string]any{}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return s.listTools(), nil
	case "tools/call":
		return s.callTool(request.Params)
	default:
		return nil, &Error{Code: CodeMethodNotFound, Message: "method not found: " + request.Method}
	}
}

// initialize is the MCP handshake.
func (s *Server) initialize() map[string]any {
	return map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "portal", "version": s.version},
		"instructions": "Read the Monograph design system: list_components, then " +
			"get_component_spec for parameters, render_component for HTML to paste " +
			"into a study. get_theme and set_theme read and write portal.theme.json.",
	}
}

// toolDef is one entry of tools/list.
type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// listTools reports the five named tools plus one render_<component> shortcut
// per component.
func (s *Server) listTools() map[string]any {
	tools := []toolDef{
		{
			Name:        "list_components",
			Description: "List the components in the design system vault with their parameter names.",
			InputSchema: objectSchema(nil, nil),
		},
		{
			Name:        "get_component_spec",
			Description: "Return one component's parameters and its HTML template contract.",
			InputSchema: objectSchema(map[string]any{"component": stringProp("Component name, hyphen or underscore spelling.")}, []string{"component"}),
		},
		{
			Name:        "render_component",
			Description: "Render a component to an HTML snippet for inline pasting into a study.",
			InputSchema: objectSchema(map[string]any{
				"component": stringProp("Component name, hyphen or underscore spelling."),
				"props":     map[string]any{"type": "object", "description": "Component properties, keyed by parameter name."},
			}, []string{"component"}),
		},
		{
			Name:        "get_theme",
			Description: "Return the active portal theme document and where it came from.",
			InputSchema: objectSchema(nil, nil),
		},
		{
			Name:        "set_theme",
			Description: "Merge a patch into portal.theme.json. Accepts density, theme, typography.<key> and layout.<key>.",
			InputSchema: objectSchema(map[string]any{
				"density":    stringProp("Spacing preset: dense, compact or comfortable."),
				"theme":      stringProp("Theme name."),
				"typography": map[string]any{"type": "object", "description": "Typography fields such as fontSerif."},
				"layout":     map[string]any{"type": "object", "description": "Layout fields such as contentWidth."},
			}, nil),
		},
	}
	for _, spec := range s.backend.Components() {
		props := map[string]any{}
		var required []string
		for _, param := range spec.Params {
			props[param.Name] = stringProp(param.Description)
			if param.Required {
				required = append(required, param.Name)
			}
		}
		tools = append(tools, toolDef{
			Name:        toolName(spec.Name),
			Description: "Render the " + spec.Name + " component: " + spec.Summary,
			InputSchema: objectSchema(props, required),
		})
	}
	return map[string]any{"tools": tools}
}

func stringProp(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func objectSchema(properties map[string]any, required []string) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// callParams is the tools/call payload. Arguments is decoded loosely because
// render_component carries an object and set_theme carries scalars; both are
// flattened to strings by arguments().
type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// callTool executes a tools/call request.
func (s *Server) callTool(raw json.RawMessage) (any, *Error) {
	var params callParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, &Error{Code: CodeInvalidParams, Message: "invalid params: " + err.Error()}
		}
	}
	if strings.TrimSpace(params.Name) == "" {
		return nil, &Error{Code: CodeInvalidParams, Message: "tools/call needs a tool name"}
	}
	args := arguments(params.Arguments)

	switch params.Name {
	case "list_components":
		return s.listComponents(), nil
	case "get_component_spec":
		return s.getComponentSpec(args)
	case "render_component":
		return s.renderComponent(args)
	case "get_theme":
		return s.getTheme()
	case "set_theme":
		return s.setTheme(args)
	}

	// render_<component> shortcuts.
	if name, ok := strings.CutPrefix(params.Name, "render_"); ok {
		if _, found := s.backend.Spec(name); found {
			return s.render(name, args), nil
		}
	}
	return nil, &Error{Code: CodeInvalidParams, Message: "unknown tool " + params.Name}
}

// arguments flattens a JSON object to strings. A nested object (render_component
// props, set_theme typography) yields dotted keys: typography.fontSerif.
func arguments(raw json.RawMessage) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 {
		return out
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return out
	}
	for key, value := range decoded {
		flatten(out, key, value)
	}
	return out
}

func flatten(out map[string]string, prefix string, value any) {
	switch typed := value.(type) {
	case nil:
		return
	case map[string]any:
		for key, nested := range typed {
			flatten(out, prefix+"."+key, nested)
		}
	case string:
		out[prefix] = typed
	case bool, float64:
		out[prefix] = fmt.Sprint(typed)
	default:
		raw, err := json.Marshal(typed)
		if err != nil {
			return
		}
		out[prefix] = string(raw)
	}
}

// listComponents reports every component and its parameters.
func (s *Server) listComponents() toolResult {
	var b strings.Builder
	for _, spec := range s.backend.Components() {
		names := make([]string, 0, len(spec.Params))
		for _, param := range spec.Params {
			entry := param.Name + ":" + param.Type
			if param.Required {
				entry += "*"
			}
			names = append(names, entry)
		}
		fmt.Fprintf(&b, "%s (%s)\n", spec.Name, strings.Join(names, ", "))
	}
	return textResult(strings.TrimRight(b.String(), "\n"))
}

// getComponentSpec returns the spec document.
func (s *Server) getComponentSpec(args map[string]string) (any, *Error) {
	name := args["component"]
	if name == "" {
		name = args["name"]
	}
	spec, ok := s.backend.Spec(name)
	if !ok {
		return nil, &Error{Code: CodeInvalidParams, Message: "unknown component " + name}
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return nil, &Error{Code: CodeInternalError, Message: err.Error()}
	}
	return textResult(string(raw)), nil
}

// renderComponent renders the named component with the props it was given. The
// props may arrive as an object or as flat arguments beside "component".
func (s *Server) renderComponent(args map[string]string) (any, *Error) {
	name := args["component"]
	if name == "" {
		name = args["name"]
	}
	spec, ok := s.backend.Spec(name)
	if !ok {
		return nil, &Error{Code: CodeInvalidParams, Message: "unknown component " + name}
	}
	props := map[string]string{}
	for key, value := range args {
		if key == "component" || key == "name" {
			continue
		}
		props[strings.TrimPrefix(key, "props.")] = value
	}
	return s.render(spec.Name, props), nil
}

// render renders one component, reporting a missing required parameter as a
// tool error rather than emitting a snippet with an empty slot.
func (s *Server) render(name string, props map[string]string) toolResult {
	spec, ok := s.backend.Spec(name)
	if !ok {
		return errorResult("unknown component " + name)
	}
	if missing := MissingParams(spec, props); len(missing) > 0 {
		return errorResult("missing required parameter(s) for " + spec.Name + ": " + strings.Join(missing, ", "))
	}
	return textResult(s.backend.Render(spec.Name, props))
}

// getTheme returns the theme document and its source.
func (s *Server) getTheme() (any, *Error) {
	theme, found, err := s.backend.LoadTheme()
	if err != nil {
		return nil, &Error{Code: CodeInternalError, Message: err.Error()}
	}
	raw, err := json.MarshalIndent(theme, "", "  ")
	if err != nil {
		return nil, &Error{Code: CodeInternalError, Message: err.Error()}
	}
	source := DefaultThemePath
	if backend, ok := s.backend.(*FileBackend); ok {
		source = backend.ThemePath()
	}
	if !found {
		source += " (built-in default)"
	}
	return textResult(source + "\n" + string(raw)), nil
}

// setTheme merges the patch and persists it.
func (s *Server) setTheme(args map[string]string) (any, *Error) {
	patch := map[string]any{}
	for key, value := range args {
		switch {
		case key == "density", key == "theme":
			patch[key] = value
		case strings.HasPrefix(key, "typography."), strings.HasPrefix(key, "layout."):
			patch[key] = value
		}
	}
	if len(patch) == 0 {
		return nil, &Error{Code: CodeInvalidParams, Message: "set_theme needs at least one of density, theme, typography.<key>, layout.<key>"}
	}
	theme, err := s.backend.SaveTheme(patch)
	if err != nil {
		var rpcErr *Error
		if errors.As(err, &rpcErr) {
			return nil, rpcErr
		}
		if strings.HasPrefix(err.Error(), "unknown ") || strings.Contains(err.Error(), "must be") {
			return nil, &Error{Code: CodeInvalidParams, Message: err.Error()}
		}
		return nil, &Error{Code: CodeInternalError, Message: err.Error()}
	}
	raw, err := json.MarshalIndent(theme, "", "  ")
	if err != nil {
		return nil, &Error{Code: CodeInternalError, Message: err.Error()}
	}
	return textResult("theme updated\n" + string(raw)), nil
}

// write emits one response frame.
func (s *Server) write(response Response) bool { return s.writeJSON(response) }

// writeJSON emits one JSON document as a single newline-terminated frame.
func (s *Server) writeJSON(payload any) bool {
	encoder := json.NewEncoder(s.out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		if s.errOut != nil {
			fmt.Fprintf(s.errOut, "mcp: write response: %v\n", err)
		}
		return false
	}
	return true
}
