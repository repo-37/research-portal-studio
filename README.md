# R&D Portal (`research-portal-studio`)

A deterministic documentation compiler and static site generator written in Go that compiles scientific, architectural, and agentic research repositories into high-performance, accessible multi-page portals styled with the **Monograph Editorial R&D Design System**.

---

## Key Capabilities

1. **Single-Binary Engine (`portal`)**:
   - Zero-dependency static compilation, local HTTP serving, and agent authoring unified in one Go binary.
   - Built on `github.com/yuin/goldmark` CommonMark AST.
2. **Monograph Editorial Typography & Grayscale Tokens**:
   - Classical academic authority: `Tinos` serif headlines, `Arimo` grotesque sans UI, and `Cousine` tabular monospace.
   - Pure luminance grayscale scale (`#09090B` to `#FAFAFA`) with 1px hairline structural borders and zero drop-shadows.
3. **Local Stdio MCP Server (`portal mcp`)**:
   - 100% offline JSON-RPC 2.0 Model Context Protocol endpoint for AI coding agents.
   - JIT discovery and rendering of design-system component snippets directly into studies.
4. **Minimal Scratch Docker Container (<15MB)**:
   - Ultra-lightweight multi-stage container runnable as both a standing static server and an interactive stdio MCP tool.

---

## Directory Structure

```text
research-portal-studio/
├── cmd/
│   └── portal/             # Main executable CLI entrypoint (build, serve, mcp)
├── internal/
│   ├── compiler/           # Goldmark AST parser & 6-part scientific canon transformer
│   ├── components/         # Embedded HTML component templates & JSON schemas
│   └── mcp/                # Stdio JSON-RPC 2.0 MCP server implementation
├── docs/                   # Developer guides & architectural documentation
├── style.css               # Monograph grayscale tokens & CSS cascade layers
├── app.js                  # Lightweight vanilla JS controller (hotkeys, quick search)
├── Dockerfile              # Minimal multi-stage scratch build (<15MB)
└── compose.yaml            # Local development & viewing orchestration
```

---

## Quickstart

### 1. Build Single Static Binary
```bash
go build -trimpath -ldflags="-s -w" -o bin/portal ./cmd/portal
```

### 2. Compile Research Studies
```bash
./bin/portal build --source ./studies --output ./dist-portal
```

### 3. Serve Locally
```bash
./bin/portal serve --addr :8080 --dir ./dist-portal
```

### 4. Connect AI Agents to Local MCP Server
Add to your client's MCP configuration (`~/.gemini/settings.json`, `.cursor/mcp.json`, etc.):
```json
{
  "mcpServers": {
    "rd-portal": {
      "command": "/mnt/data/projects/research-portal-studio/bin/portal",
      "args": ["mcp"]
    }
  }
}
```
