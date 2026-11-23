package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// harness pairs a server with its captured stdout.
type harness struct {
	server  *Server
	backend *FileBackend
	out     *bytes.Buffer
}

// newHarness builds a server over a theme file inside a temporary directory.
func newHarness(t *testing.T, theme string) *harness {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, DefaultThemePath)
	if theme != "" {
		if err := os.WriteFile(path, []byte(theme), 0o644); err != nil {
			t.Fatalf("seed theme: %v", err)
		}
	}
	backend := NewFileBackend(path)
	out := &bytes.Buffer{}
	return &harness{server: NewServer(out, &bytes.Buffer{}, backend), backend: backend, out: out}
}

// send feeds one frame and returns the single response it produced.
func (h *harness) send(t *testing.T, frame string) Response {
	t.Helper()
	h.out.Reset()
	if !h.server.HandleFrame([]byte(frame)) {
		t.Fatalf("HandleFrame stopped the stream for frame %s", frame)
	}
	lines := strings.Split(strings.TrimSpace(h.out.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("want 1 response frame, got %d: %q", len(lines), h.out.String())
	}
	var response Response
	if err := json.Unmarshal([]byte(lines[0]), &response); err != nil {
		t.Fatalf("decode response %q: %v", lines[0], err)
	}
	return response
}

// call sends a tools/call frame for one tool.
func (h *harness) call(t *testing.T, tool string, args map[string]any) Response {
	t.Helper()
	params := map[string]any{"name": tool}
	if args != nil {
		params["arguments"] = args
	}
	raw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  params,
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return h.send(t, string(raw))
}

// textOf extracts the first text content block of a tool result.
func textOf(t *testing.T, response Response) string {
	t.Helper()
	if response.Error != nil {
		t.Fatalf("unexpected rpc error: %+v", response.Error)
	}
	encoded, err := json.Marshal(response.Result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var result struct {
		Content []content `json:"content"`
		IsError bool      `json:"isError"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatalf("decode tool result %s: %v", encoded, err)
	}
	if len(result.Content) == 0 {
		t.Fatalf("tool result carries no content: %s", encoded)
	}
	return result.Content[0].Text
}

// isErrorOf reports whether a tool result sets isError.
func isErrorOf(t *testing.T, response Response) bool {
	t.Helper()
	encoded, err := json.Marshal(response.Result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var result struct {
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatalf("decode tool result %s: %v", encoded, err)
	}
	return result.IsError
}

func TestInitializeHandshake(t *testing.T) {
	h := newHarness(t, "")
	response := h.send(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"test"}}}`)
	if response.Error != nil {
		t.Fatalf("initialize returned error: %+v", response.Error)
	}
	result, ok := response.Result.(map[string]any)
	if !ok {
		t.Fatalf("result is %T, want object", response.Result)
	}
	if got := result["protocolVersion"]; got != ProtocolVersion {
		t.Errorf("protocolVersion = %v, want %s", got, ProtocolVersion)
	}
	info, ok := result["serverInfo"].(map[string]any)
	if !ok {
		t.Fatalf("serverInfo is %T, want object", result["serverInfo"])
	}
	if info["name"] != "portal" {
		t.Errorf("serverInfo.name = %v, want portal", info["name"])
	}
	caps, ok := result["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities is %T, want object", result["capabilities"])
	}
	if _, ok := caps["tools"]; !ok {
		t.Errorf("capabilities.tools missing: %v", caps)
	}
}

func TestToolsListNamesEveryDocumentedTool(t *testing.T) {
	h := newHarness(t, "")
	response := h.send(t, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if response.Error != nil {
		t.Fatalf("tools/list returned error: %+v", response.Error)
	}

	encoded, err := json.Marshal(response.Result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var listed struct {
		Tools []toolDef `json:"tools"`
	}
	if err := json.Unmarshal(encoded, &listed); err != nil {
		t.Fatalf("decode tools: %v", err)
	}

	found := map[string]bool{}
	for _, tool := range listed.Tools {
		found[tool.Name] = true
		if tool.Description == "" {
			t.Errorf("tool %s has no description", tool.Name)
		}
		if tool.InputSchema["type"] != "object" {
			t.Errorf("tool %s inputSchema.type = %v, want object", tool.Name, tool.InputSchema["type"])
		}
	}
	for _, want := range []string{
		"list_components",
		"get_component_spec",
		"render_component",
		"get_theme",
		"set_theme",
		"render_callout",
		"render_study_card",
	} {
		if !found[want] {
			t.Errorf("tool %s missing from tools/list", want)
		}
	}
	if got := len(listed.Tools); got != 5+len(DefaultCatalog()) {
		t.Errorf("tool count = %d, want %d", got, 5+len(DefaultCatalog()))
	}
}

func TestListComponentsReportsNamesAndParams(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "list_components", nil))
	for _, want := range []string{"callout (kind:NOTE|WARNING|IMPORTANT*, body:string*)", "study-card", "data-table", "mermaid-frame", "ascii-frame"} {
		if !strings.Contains(text, want) {
			t.Errorf("list_components output missing %q:\n%s", want, text)
		}
	}
}

func TestGetComponentSpecReturnsTemplateContract(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "get_component_spec", map[string]any{"component": "callout"}))
	var spec ComponentSpec
	if err := json.Unmarshal([]byte(text), &spec); err != nil {
		t.Fatalf("spec is not JSON: %v\n%s", err, text)
	}
	if spec.Name != "callout" {
		t.Errorf("spec.Name = %q, want callout", spec.Name)
	}
	if len(spec.Params) != 2 {
		t.Errorf("spec.Params = %d, want 2", len(spec.Params))
	}
	if !strings.Contains(spec.Template, "{{body}}") {
		t.Errorf("spec.Template = %q, want a {{body}} slot", spec.Template)
	}
}

func TestGetComponentSpecAcceptsUnderscoreSpelling(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "get_component_spec", map[string]any{"component": "study_card"}))
	if !strings.Contains(text, `"study-card"`) {
		t.Errorf("underscore spelling did not resolve:\n%s", text)
	}
}

func TestGetComponentSpecUnknownComponentIsInvalidParams(t *testing.T) {
	h := newHarness(t, "")
	response := h.call(t, "get_component_spec", map[string]any{"component": "nope"})
	if response.Error == nil || response.Error.Code != CodeInvalidParams {
		t.Fatalf("want %d, got %+v", CodeInvalidParams, response.Error)
	}
	if !strings.Contains(response.Error.Message, "nope") {
		t.Errorf("message %q does not name the component", response.Error.Message)
	}
}

func TestRenderComponentFromPropsObject(t *testing.T) {
	h := newHarness(t, "")
	response := h.call(t, "render_component", map[string]any{
		"component": "callout",
		"props":     map[string]any{"kind": "WARNING", "body": "<p>disk full</p>"},
	})
	if isErrorOf(t, response) {
		t.Fatalf("render reported an error: %s", textOf(t, response))
	}
	want := `<aside class="callout callout-warning"><p>disk full</p></aside>`
	if got := textOf(t, response); got != want {
		t.Errorf("render = %q, want %q", got, want)
	}
}

func TestRenderComponentFromFlatArguments(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "render_component", map[string]any{
		"component": "mermaid-frame",
		"source":    "flowchart TD; A-->B",
	}))
	if !strings.Contains(text, "flowchart TD; A--&gt;B") && !strings.Contains(text, "flowchart TD; A-->B") {
		t.Errorf("render = %q, want the mermaid source inside the frame", text)
	}
	if !strings.HasPrefix(text, `<div class="mermaid-frame">`) {
		t.Errorf("render = %q, want the frame wrapper", text)
	}
}

func TestRenderComponentShortcutTool(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "render_callout", map[string]any{"kind": "note", "body": "hi"}))
	if text != `<aside class="callout callout-note">hi</aside>` {
		t.Errorf("render_callout = %q", text)
	}
}

func TestRenderComponentMissingRequiredParamIsToolError(t *testing.T) {
	h := newHarness(t, "")
	response := h.call(t, "render_component", map[string]any{
		"component": "callout",
		"props":     map[string]any{"kind": "NOTE"},
	})
	if !isErrorOf(t, response) {
		t.Fatalf("missing body did not set isError: %s", textOf(t, response))
	}
	if msg := textOf(t, response); !strings.Contains(msg, "body") {
		t.Errorf("error %q does not name the missing parameter", msg)
	}
}

func TestGetThemeFallsBackToBuiltInDefault(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "get_theme", nil))
	if !strings.Contains(text, "(built-in default)") {
		t.Errorf("get_theme did not name the default: %q", text)
	}
	if !strings.Contains(text, `"monograph-default"`) {
		t.Errorf("get_theme did not return the default document: %q", text)
	}
}

func TestGetThemeReadsProjectFile(t *testing.T) {
	h := newHarness(t, `{"theme":"custom","density":"dense","spacingScale":{"choice":"dense","options":{"dense":{"paddingCard":"0.5rem"}}}}`)
	text := textOf(t, h.call(t, "get_theme", nil))
	if !strings.Contains(text, `"custom"`) {
		t.Errorf("get_theme ignored the project file: %q", text)
	}
	if strings.Contains(text, "(built-in default)") {
		t.Errorf("get_theme reported a default while a file exists: %q", text)
	}
}

func TestSetThemePersistsDensity(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "set_theme", map[string]any{"density": "comfortable"}))
	if !strings.Contains(text, `"density": "comfortable"`) {
		t.Errorf("set_theme result = %q", text)
	}

	onDisk, err := os.ReadFile(h.backend.ThemePath())
	if err != nil {
		t.Fatalf("read written theme: %v", err)
	}
	var written map[string]any
	if err := json.Unmarshal(onDisk, &written); err != nil {
		t.Fatalf("written theme is not JSON: %v\n%s", err, onDisk)
	}
	if written["density"] != "comfortable" {
		t.Errorf("written density = %v, want comfortable", written["density"])
	}
	scale, ok := written["spacingScale"].(map[string]any)
	if !ok {
		t.Fatalf("written spacingScale is %T", written["spacingScale"])
	}
	if scale["choice"] != "comfortable" {
		t.Errorf("written spacingScale.choice = %v, want comfortable", scale["choice"])
	}
}

func TestSetThemeRejectsUnknownDensity(t *testing.T) {
	h := newHarness(t, "")
	response := h.call(t, "set_theme", map[string]any{"density": "cavernous"})
	if response.Error == nil || response.Error.Code != CodeInvalidParams {
		t.Fatalf("want %d, got %+v", CodeInvalidParams, response.Error)
	}
	if _, err := os.Stat(h.backend.ThemePath()); !os.IsNotExist(err) {
		t.Errorf("a rejected patch wrote the theme file anyway")
	}
}

func TestSetThemeAcceptsTypographyField(t *testing.T) {
	h := newHarness(t, "")
	text := textOf(t, h.call(t, "set_theme", map[string]any{"typography": map[string]any{"fontSerif": "Georgia, serif"}}))
	if !strings.Contains(text, `"fontSerif": "Georgia, serif"`) {
		t.Errorf("typography patch not applied: %q", text)
	}
}

func TestSetThemeRejectsEmptyPatch(t *testing.T) {
	h := newHarness(t, "")
	response := h.call(t, "set_theme", map[string]any{"unknownField": "x"})
	if response.Error == nil || response.Error.Code != CodeInvalidParams {
		t.Fatalf("want %d, got %+v", CodeInvalidParams, response.Error)
	}
}

func TestUnknownToolIsInvalidParams(t *testing.T) {
	h := newHarness(t, "")
	response := h.call(t, "summon_portal", nil)
	if response.Error == nil || response.Error.Code != CodeInvalidParams {
		t.Fatalf("want %d, got %+v", CodeInvalidParams, response.Error)
	}
}

func TestUnknownMethodIsMethodNotFound(t *testing.T) {
	h := newHarness(t, "")
	response := h.send(t, `{"jsonrpc":"2.0","id":9,"method":"resources/list"}`)
	if response.Error == nil || response.Error.Code != CodeMethodNotFound {
		t.Fatalf("want %d, got %+v", CodeMethodNotFound, response.Error)
	}
	if !strings.Contains(response.Error.Message, "resources/list") {
		t.Errorf("message %q does not name the method", response.Error.Message)
	}
}

func TestParseErrorRepliesWithNullID(t *testing.T) {
	h := newHarness(t, "")
	h.out.Reset()
	if !h.server.HandleFrame([]byte(`{"jsonrpc":"2.0","id":1,`)) {
		t.Fatal("HandleFrame stopped on a parse error")
	}
	frame := strings.TrimSpace(h.out.String())
	if !strings.Contains(frame, `"id":null`) {
		t.Errorf("parse error frame = %q, want a null id", frame)
	}
	var response Response
	if err := json.Unmarshal([]byte(frame), &response); err != nil {
		t.Fatalf("decode parse error: %v", err)
	}
	if response.Error == nil || response.Error.Code != CodeParseError {
		t.Fatalf("want %d, got %+v", CodeParseError, response.Error)
	}
}

func TestNotificationGetsNoReply(t *testing.T) {
	h := newHarness(t, "")
	h.out.Reset()
	for _, frame := range []string{
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":null,"method":"tools/list"}`,
	} {
		if !h.server.HandleFrame([]byte(frame)) {
			t.Fatalf("HandleFrame stopped on notification %s", frame)
		}
	}
	if got := strings.TrimSpace(h.out.String()); got != "" {
		t.Errorf("notification produced a frame: %q", got)
	}
}

func TestPingAnswersEmptyObject(t *testing.T) {
	h := newHarness(t, "")
	response := h.send(t, `{"jsonrpc":"2.0","id":4,"method":"ping"}`)
	if response.Error != nil {
		t.Fatalf("ping returned error: %+v", response.Error)
	}
	if string(response.ID) != "4" {
		t.Errorf("id = %s, want 4", response.ID)
	}
}

func TestBatchRequestIsAnsweredAsArray(t *testing.T) {
	h := newHarness(t, "")
	h.out.Reset()
	if !h.server.HandleFrame([]byte(`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"tools/list"}]`)) {
		t.Fatal("HandleFrame stopped on a batch")
	}
	var responses []Response
	if err := json.Unmarshal([]byte(strings.TrimSpace(h.out.String())), &responses); err != nil {
		t.Fatalf("batch reply is not an array: %v\n%s", err, h.out.String())
	}
	if len(responses) != 2 {
		t.Fatalf("batch reply has %d responses, want 2", len(responses))
	}
}

func TestServeLoopsOverNewlineFrames(t *testing.T) {
	h := newHarness(t, "")
	out := &bytes.Buffer{}
	server := NewServer(out, &bytes.Buffer{}, h.backend)

	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		``,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_theme"}}`,
	}, "\n")

	if err := server.Serve(strings.NewReader(in)); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d frames, want 3: %q", len(lines), out.String())
	}
	ids := make([]string, 0, len(lines))
	for _, line := range lines {
		var response Response
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("decode frame %q: %v", line, err)
		}
		if response.JSONRPC != "2.0" {
			t.Errorf("jsonrpc = %q, want 2.0", response.JSONRPC)
		}
		ids = append(ids, string(response.ID))
	}
	if got := strings.Join(ids, ","); got != "1,2,3" {
		t.Errorf("responded to ids %s, want 1,2,3", got)
	}
}

func TestServeStdioFunctionWiresBackend(t *testing.T) {
	dir := t.TempDir()
	out := &bytes.Buffer{}
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_components"}}` + "\n")
	if err := ServeStdio(in, out, &bytes.Buffer{}, NewFileBackend(filepath.Join(dir, DefaultThemePath))); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	if !strings.Contains(out.String(), "study-card") {
		t.Errorf("ServeStdio reply = %q", out.String())
	}
}

func TestDefaultCatalogIsInternallyConsistent(t *testing.T) {
	for _, spec := range DefaultCatalog() {
		if spec.Name == "" || spec.Summary == "" || spec.Template == "" {
			t.Errorf("spec %+v is incomplete", spec)
		}
		if normalizeName(spec.Name) != spec.Name {
			t.Errorf("spec name %q is not in hyphen form", spec.Name)
		}
		for _, param := range spec.Params {
			if !strings.Contains(spec.Template, "{{"+param.Name+"}}") {
				t.Errorf("spec %s declares %s but its template has no slot", spec.Name, param.Name)
			}
		}
	}
}

func TestMergeThemeRejectsUnknownField(t *testing.T) {
	if _, err := MergeTheme(defaultThemeDocument(), map[string]any{"palette": "blue"}); err == nil {
		t.Fatal("MergeTheme accepted an unknown field")
	}
}

func TestMergeThemeHandlesFlatSpacingScaleDocument(t *testing.T) {
	// The shape docs/usage/THEME_CONFIGURATION.md section 1 prints.
	flat := map[string]any{
		"density": "compact",
		"spacingScale": map[string]any{
			"dense":       map[string]any{"paddingCard": "0.5rem"},
			"compact":     map[string]any{"paddingCard": "1rem"},
			"comfortable": map[string]any{"paddingCard": "1.5rem"},
		},
	}
	merged, err := MergeTheme(flat, map[string]any{"density": "dense"})
	if err != nil {
		t.Fatalf("MergeTheme: %v", err)
	}
	if merged["density"] != "dense" {
		t.Errorf("density = %v, want dense", merged["density"])
	}
}
