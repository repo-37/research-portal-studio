package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile writes content under dir and returns the full path.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// runCLI invokes the dispatcher and returns exit code, stdout and stderr.
func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunDispatchesCommands(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{"no arguments", nil, exitUsage, ""},
		{"help", []string{"help"}, exitOK, "Usage:"},
		{"long help flag", []string{"--help"}, exitOK, "Commands:"},
		{"version", []string{"version"}, exitOK, "portal " + Version},
		{"unknown command", []string{"teleport"}, exitUsage, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(tc.args...)
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tc.wantCode, stderr)
			}
			if tc.wantOut != "" && !strings.Contains(stdout, tc.wantOut) {
				t.Fatalf("stdout %q does not contain %q", stdout, tc.wantOut)
			}
			if tc.wantCode == exitUsage && !strings.Contains(stderr, "portal") {
				t.Fatalf("usage error printed nothing useful: %q", stderr)
			}
		})
	}
}

func TestBuildCompilesDiscoveredMarkdown(t *testing.T) {
	source := t.TempDir()
	output := t.TempDir()
	writeFile(t, source, "README.md", "---\ntitle: Executive Summary\n---\n# Executive Summary\n\nSee [the method](docs/method.md#intro).\n")
	writeFile(t, source, "docs/method.md", "# Voxel Method\n\n| a | b |\n|---|---|\n| 1 | 2 |\n")

	code, stdout, stderr := runCLI("build", "--source", source, "--output", output)
	if code != exitOK {
		t.Fatalf("build exit = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "2 page(s)") {
		t.Fatalf("build stdout = %q, want the page count", stdout)
	}

	index, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatalf("index.html missing: %v", err)
	}
	page := string(index)
	for _, want := range []string{
		"<title>Executive Summary - Research Portal Studio</title>",
		`href="docs/method.html#intro"`, // .md links become .html, anchors kept
		`class="nav-list"`,
		`href="index.html" class="is-active"`,
		"--font-serif: \"Tinos\", \"Times New Roman\", serif;",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("index.html does not contain %q", want)
		}
	}

	if _, err := os.Stat(filepath.Join(output, "docs/method.html")); err != nil {
		t.Fatalf("nested page missing: %v", err)
	}
	themeCSS, err := os.ReadFile(filepath.Join(output, "theme.css"))
	if err != nil {
		t.Fatalf("theme.css missing: %v", err)
	}
	if !strings.Contains(string(themeCSS), "@layer tokens") {
		t.Fatalf("theme.css lacks the token layer: %q", themeCSS)
	}
	method, err := os.ReadFile(filepath.Join(output, "docs/method.html"))
	if err != nil {
		t.Fatalf("read nested page: %v", err)
	}
	if !strings.Contains(string(method), "<table>") {
		t.Fatalf("nested page lost the table extension: %s", method)
	}
}

func TestBuildRejectsMissingSource(t *testing.T) {
	code, _, stderr := runCLI("build", "--source", filepath.Join(t.TempDir(), "absent"), "--output", t.TempDir())
	if code != exitFail {
		t.Fatalf("exit = %d, want %d", code, exitFail)
	}
	if !strings.Contains(stderr, "not a directory") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestThemeDefaultsAndCSS(t *testing.T) {
	theme := defaultTheme()
	if err := theme.Validate(); err != nil {
		t.Fatalf("built-in theme is invalid: %v", err)
	}
	if theme.Density != "compact" {
		t.Fatalf("default density = %q, want compact", theme.Density)
	}

	css := theme.CSS()
	for _, want := range []string{
		"@layer reset, tokens, layout, components, editorial;",
		"--sidebar-w: 270px;",
		"--padding-card: 1rem;",
		"--primary: #09090B;",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("CSS does not contain %q", want)
		}
	}

	theme.Density = "colossal"
	if err := theme.Validate(); err == nil {
		t.Fatal("Validate accepted an unknown density")
	}
}

func TestQuoteFontStack(t *testing.T) {
	cases := map[string]string{
		"Tinos, 'Times New Roman', serif":  `"Tinos", "Times New Roman", serif`,
		"Arimo, -apple-system, sans-serif": `"Arimo", "-apple-system", sans-serif`,
		`sans-serif`:                       `sans-serif`,
	}
	for input, want := range cases {
		if got := quoteFontStack(input); got != want {
			t.Fatalf("quoteFontStack(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestThemeSetPersistsDensity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "portal.theme.json")

	code, _, stderr := runCLI("theme", "set", "--path", path, "--density", "dense", "--font-mono", "Iosevka, monospace")
	if code != exitOK {
		t.Fatalf("theme set exit = %d, stderr %q", code, stderr)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("theme file not written: %v", err)
	}
	var saved Theme
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("theme file is not JSON: %v", err)
	}
	if saved.Density != "dense" || saved.SpacingScale.Choice != "dense" {
		t.Fatalf("density = %q / choice %q, want dense for both", saved.Density, saved.SpacingScale.Choice)
	}
	if saved.Typography.FontMono != "Iosevka, monospace" {
		t.Fatalf("font mono = %q", saved.Typography.FontMono)
	}
	if got := saved.ActiveSpacing().GapGrid; got != "0.5rem" {
		t.Fatalf("dense gap grid = %q, want 0.5rem", got)
	}

	if code, _, _ := runCLI("theme", "set", "--path", path, "--density", "colossal"); code != exitUsage {
		t.Fatalf("unknown density exit = %d, want %d", code, exitUsage)
	}
	if code, _, _ := runCLI("theme", "set", "--path", path); code != exitUsage {
		t.Fatalf("empty theme set exit = %d, want %d", code, exitUsage)
	}
	if code, stdout, _ := runCLI("theme", "get", "--path", path); code != exitOK || !strings.Contains(stdout, `"density": "dense"`) {
		t.Fatalf("theme get exit = %d, stdout %q", code, stdout)
	}
}

func TestThemeInitWritesDefaultsOnceThenLeavesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portal.theme.json")

	code, stdout, stderr := runCLI("theme", "init", "--path", path)
	if code != exitOK {
		t.Fatalf("theme init exit = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "wrote") {
		t.Fatalf("theme init stdout = %q", stdout)
	}

	theme, found, err := loadTheme(path)
	if err != nil || !found {
		t.Fatalf("loadTheme after init = found %v, err %v", found, err)
	}
	if theme.Density != defaultTheme().Density {
		t.Fatalf("init density = %q", theme.Density)
	}

	// A second init must not overwrite an edited theme.
	edited := theme
	edited.Theme = "edited-by-operator"
	if err := edited.WriteFile(path); err != nil {
		t.Fatalf("write edited theme: %v", err)
	}
	if code, stdout, _ := runCLI("theme", "init", "--path", path); code != exitOK || !strings.Contains(stdout, "left unchanged") {
		t.Fatalf("second init exit = %d, stdout %q", code, stdout)
	}
	reloaded, _, err := loadTheme(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Theme != "edited-by-operator" {
		t.Fatalf("second init clobbered the theme: %q", reloaded.Theme)
	}
}

func TestServeHandlerServesCompiledPortal(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "index.html", "<!doctype html><title>portal</title>")
	writeFile(t, dir, "docs/page.html", "<!doctype html><title>page</title>")
	server := httptest.NewServer(serveHandler(dir))
	defer server.Close()

	cases := []struct {
		path     string
		wantCode int
		wantBody string
	}{
		{"/", http.StatusOK, "portal"},
		{"/docs/page.html", http.StatusOK, "page"},
		{"/healthz", http.StatusOK, "ok"},
		{"/absent.html", http.StatusNotFound, ""},
	}
	for _, tc := range cases {
		response, err := http.Get(server.URL + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		body := new(bytes.Buffer)
		body.ReadFrom(response.Body)
		response.Body.Close()
		if response.StatusCode != tc.wantCode {
			t.Fatalf("GET %s = %d, want %d", tc.path, response.StatusCode, tc.wantCode)
		}
		if tc.wantBody != "" && !strings.Contains(body.String(), tc.wantBody) {
			t.Fatalf("GET %s body %q does not contain %q", tc.path, body.String(), tc.wantBody)
		}
	}
}

func TestServeHandlerStyledNotFound(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "index.html", "<!doctype html><title>portal</title>")
	server := httptest.NewServer(serveHandler(dir))
	defer server.Close()

	response, err := http.Get(server.URL + "/missing-page.html")
	if err != nil {
		t.Fatalf("GET missing page: %v", err)
	}
	defer response.Body.Close()
	body := new(bytes.Buffer)
	if _, err := body.ReadFrom(response.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusNotFound)
	}
	if got := response.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", got)
	}
	if !strings.Contains(body.String(), "<!doctype html>") || !strings.Contains(body.String(), "Page not found") {
		t.Fatalf("body is not the styled 404 page: %q", body.String())
	}
	if strings.Contains(body.String(), "404 page not found") {
		t.Fatalf("body still holds the plain-text 404: %q", body.String())
	}
}

// mcpFrame builds one newline-delimited request frame.
func mcpFrame(t *testing.T, value map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode frame: %v", err)
	}
	return string(raw) + "\n"
}

// serveAddrPort splits a host:port address and fails when it is malformed.
func serveAddrPort(t *testing.T, addr string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", addr, err)
	}
	return port
}

func TestDefaultServeAddrUsesPort9909(t *testing.T) {
	t.Setenv("PORTAL_ADDR", "")
	t.Setenv("PORTAL_PORT", "")
	t.Setenv("TAILSCALE_IP", "")

	addr := defaultServeAddr()
	if got := serveAddrPort(t, addr); got != "9909" {
		t.Fatalf("defaultServeAddr() = %q, port %q, want port 9909", addr, got)
	}
}

func TestDefaultServeAddrEnvOverrides(t *testing.T) {
	t.Run("PORTAL_ADDR is used verbatim", func(t *testing.T) {
		t.Setenv("PORTAL_ADDR", "127.0.0.1:1234")
		t.Setenv("PORTAL_PORT", "7777")
		t.Setenv("TAILSCALE_IP", "100.64.0.9")

		if got := defaultServeAddr(); got != "127.0.0.1:1234" {
			t.Fatalf("defaultServeAddr() = %q, want %q", got, "127.0.0.1:1234")
		}
	})

	t.Run("PORTAL_PORT replaces the default port", func(t *testing.T) {
		t.Setenv("PORTAL_ADDR", "")
		t.Setenv("PORTAL_PORT", "7777")
		t.Setenv("TAILSCALE_IP", "")

		addr := defaultServeAddr()
		if got := serveAddrPort(t, addr); got != "7777" {
			t.Fatalf("defaultServeAddr() = %q, port %q, want port 7777", addr, got)
		}
	})

	t.Run("TAILSCALE_IP supplies the host", func(t *testing.T) {
		t.Setenv("PORTAL_ADDR", "")
		t.Setenv("PORTAL_PORT", "")
		t.Setenv("TAILSCALE_IP", "100.64.0.5")

		if got := defaultServeAddr(); got != "100.64.0.5:9909" {
			t.Fatalf("defaultServeAddr() = %q, want %q", got, "100.64.0.5:9909")
		}
	})
}

func TestMCPServesTools(t *testing.T) {
	themePath := filepath.Join(t.TempDir(), "portal.theme.json")
	input := strings.Join([]string{
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}),
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}),
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}),
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{
			"name":      "render_callout",
			"arguments": map[string]string{"kind": "WARNING", "body": "mind the gap"},
		}}),
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": map[string]any{
			"name":      "set_theme",
			"arguments": map[string]string{"density": "comfortable"},
		}}),
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": 5, "method": "unknown/method"}),
		"{not json}\n",
	}, "")

	var stdout, stderr bytes.Buffer
	if code := runMCP([]string{"--theme", themePath}, strings.NewReader(input), &stdout, &stderr); code != exitOK {
		t.Fatalf("mcp exit = %d, stderr %q", code, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("got %d response frame(s), want 6 (notifications take no reply): %q", len(lines), stdout.String())
	}

	frames := make([]rpcResponse, len(lines))
	for i, line := range lines {
		if err := json.Unmarshal([]byte(line), &frames[i]); err != nil {
			t.Fatalf("frame %d is not JSON: %v", i, err)
		}
		if frames[i].JSONRPC != "2.0" {
			t.Fatalf("frame %d jsonrpc = %q", i, frames[i].JSONRPC)
		}
	}

	if string(frames[0].ID) != "1" || frames[0].Error != nil {
		t.Fatalf("initialize frame = %+v", frames[0])
	}
	initialize := frames[0].Result.(map[string]any)
	if initialize["protocolVersion"] != "2024-11-05" {
		t.Fatalf("protocolVersion = %v", initialize["protocolVersion"])
	}

	tools := frames[1].Result.(map[string]any)["tools"].([]any)
	if len(tools) < 5 {
		t.Fatalf("tools/list returned %d tools, want at least 5", len(tools))
	}

	if !strings.Contains(string(mustJSON(t, frames[2].Result)), "callout-warning") {
		t.Fatalf("render frame = %s", mustJSON(t, frames[2].Result))
	}

	saved, err := os.ReadFile(themePath)
	if err != nil {
		t.Fatalf("set_theme wrote no file: %v", err)
	}
	if !strings.Contains(string(saved), `"density": "comfortable"`) {
		t.Fatalf("set_theme frame = %s, file = %s", mustJSON(t, frames[3].Result), saved)
	}

	if frames[4].Error == nil || frames[4].Error.Code != -32601 {
		t.Fatalf("unknown method frame = %+v", frames[4])
	}
	if frames[5].Error == nil || frames[5].Error.Code != -32700 {
		t.Fatalf("parse error frame = %+v", frames[5])
	}
}

func TestMCPComponentSpecAndThemeGet(t *testing.T) {
	themePath := filepath.Join(t.TempDir(), "portal.theme.json")
	input := strings.Join([]string{
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": "a", "method": "tools/call", "params": map[string]any{
			"name":      "get_component_spec",
			"arguments": map[string]string{"component": "data-table"},
		}}),
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": "b", "method": "tools/call", "params": map[string]any{
			"name": "get_theme",
		}}),
		mcpFrame(t, map[string]any{"jsonrpc": "2.0", "id": "c", "method": "tools/call", "params": map[string]any{
			"name": "render_missing",
		}}),
	}, "")

	var stdout, stderr bytes.Buffer
	if code := runMCP([]string{"--theme", themePath}, strings.NewReader(input), &stdout, &stderr); code != exitOK {
		t.Fatalf("mcp exit = %d", code)
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d frames, want 3", len(lines))
	}
	if !strings.Contains(lines[0], `\"data-table\"`) && !strings.Contains(lines[0], "data-table") {
		t.Fatalf("component spec frame = %s", lines[0])
	}
	if !strings.Contains(lines[1], "monograph-default") {
		t.Fatalf("theme frame = %s", lines[1])
	}
	var failure rpcResponse
	if err := json.Unmarshal([]byte(lines[2]), &failure); err != nil {
		t.Fatalf("frame 3: %v", err)
	}
	if failure.Error == nil || failure.Error.Code != -32602 {
		t.Fatalf("unknown render tool frame = %+v", failure)
	}
}

// mustJSON renders a value for failure messages.
func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

func TestDoctorReportsEnvironment(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Study\n")
	t.Chdir(dir)

	code, stdout, stderr := runCLI("doctor", "--theme", "portal.theme.json", "--output", "dist")
	if code != exitOK {
		t.Fatalf("doctor exit = %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"[ok] binary", "[ok] markdown", "[warn] theme", "[ok] components", "[ok] output"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("doctor output lacks %q:\n%s", want, stdout)
		}
	}
	if entries, err := os.ReadDir("dist"); err != nil || len(entries) != 0 {
		t.Fatalf("doctor left files behind in dist: %v %v", entries, err)
	}
}

func TestDoctorFailsOnInvalidTheme(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Study\n")
	writeFile(t, dir, "portal.theme.json", "{\n")
	t.Chdir(dir)

	code, stdout, stderr := runCLI("doctor")
	if code != exitFail {
		t.Fatalf("doctor exit = %d, want %d", code, exitFail)
	}
	if !strings.Contains(stdout, "[fail] theme") {
		t.Fatalf("doctor output = %s", stdout)
	}
	if !strings.Contains(stderr, "cannot build a portal") {
		t.Fatalf("stderr = %q", stderr)
	}
}
