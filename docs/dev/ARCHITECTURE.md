# System Architecture & Compiler Internals

`research-portal-studio` (`portal`) implements a single-binary compilation, local serving, and agentic authoring architecture built with Go 1.24.

---

## 1. High-Level System Architecture

```mermaid
flowchart TD
    subgraph Storage["Persistent Layer"]
        MD["Markdown Studies (*.md)"]
        CONF["portal.theme.json (SSoT Theme)"]
    end

    subgraph GoBinary["Single Go Executable (portal)"]
        CLI["cmd/portal/main.go (CLI Dispatcher)"]

        subgraph DeepModules["Deep Internal Modules (internal/)"]
            Comp["compiler.Compile(opts)<br/>• Goldmark CommonMark AST<br/>• Scientific Canon Inferencer<br/>• Link Normalizer (.md -> .html)"]
            Tpl["components.Render(name, props)<br/>• //go:embed *<br/>• HTML Component Vault<br/>• Prop Interpolation Engine"]
            Thm["theme.Resolve(path)<br/>• JSON SSoT Reader/Writer<br/>• Density Presets (dense/compact/comfortable)<br/>• :root CSS Variable Synthesizer"]
            MCP["mcp.ServeStdio()<br/>• JSON-RPC 2.0 Stdio Framing<br/>• Tool Dispatcher<br/>• Read-Only Snippet Generator"]
        end

        CLI --> Comp
        CLI --> Thm
        CLI --> MCP
        Comp --> Tpl
        Comp --> Thm
        MCP --> Tpl
        MCP --> Thm
    end

    subgraph Outputs["Artifacts & Consumers"]
        HTML["dist-portal/ (Pure Static HTML/CSS)"]
        Agent["AI Coding Agent (Cursor / Gemini CLI / Claude)"]
    end

    MD --> Comp
    CONF --> Thm
    Comp --> HTML
    MCP <-->|stdio JSON-RPC| Agent
```

---

## 2. Compilation Stages (Goldmark AST)

### Stage 1: Frontmatter Stripping & Alert Pre-Processing
- Strips YAML delimiters (`--- ... ---`) from the head of Markdown documents.
- Converts GitHub-style alert callouts (`> [!NOTE]`, `> [!WARNING]`, `> [!IMPORTANT]`) into Monograph semantic callout tags before AST tree traversal.

### Stage 2: AST Node Traversal & Canon Wrapping
Utilizes `github.com/yuin/goldmark` with AST extension walkers:
1. **6-Part Scientific Canon**: Automatically detects structural headers and wraps canonical sections (Motivations, Prior Art, Methodology, Benchmarks) in Monograph `.study-card` containers.
2. **Responsive Data Tables**: Wraps Markdown pipe tables in `<div class="table-wrap"><table class="data-table">` for horizontal scroll preservation on mobile viewports.
3. **Mermaid Diagram Framing**: Wraps code blocks with language `mermaid` into `<div class="mermaid-frame"><div class="mermaid">...</div></div>`.
4. **ASCII Monospace Boxes**: Inspects pre-formatted blocks for UTF-8 box characters (`┌`, `─`, `│`, `└`) and wraps them in `<div class="ascii-frame"><pre><code class="ascii-art">...</code></pre></div>`.

### Stage 3: Cross-Document Link Normalization
All intra-corpus `<a>` links pointing to `.md` destinations are automatically converted to their compiled `.html` targets, preserving anchor fragments (`#section-id`).

### Stage 4: CSS Layer Injection & Page Synthesis
The compiled body content is wrapped in the embedded Monograph 3-Zone HTML Shell (`shell_3_zone.html`), injecting the active `:root` CSS custom property tokens derived from `portal.theme.json`.

---

## 3. Local Stdio Model Context Protocol (MCP)

To assist AI coding agents without requiring network access, `portal mcp` runs a standard JSON-RPC 2.0 loop over `os.Stdin` / `os.Stdout`:

- **`list_components`**: Returns list of all embedded components and their parameter types.
- **`get_component_spec`**: Returns schema definitions and HTML template contracts.
- **`render_component`**: JIT renders a validated HTML snippet given caller parameters for inline pasting.
- **`get_theme` / `set_theme`**: Inspects or modifies global density, typography, and layout settings in `portal.theme.json`.

---

## 4. Deep Module Design Principles

Following John Ousterhout's *Philosophy of Software Design*, all packages under `internal/` obey:
1. **Narrow Interface:** Export the absolute minimum function surface (`Compile`, `Render`, `Resolve`, `ServeStdio`).
2. **Deep Implementation:** Hide AST parsing details, file embeds, CSS variable compilation, and stdio framing behind standard Go errors.
3. **No Leaky Abstractions:** Callers never interact with raw AST nodes or JSON-RPC message envelopes directly.
