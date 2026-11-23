# SLAM Fusion Monograph — Formal Demo Bundle

This directory is the canonical reference demonstration bundle for **Research Portal Studio (`portal`)**, showcasing the complete **Monograph Editorial R&D** design system.

---

## What It Demonstrates

1. **Deterministic Multi-Page AST Compilation**:
   - Compiles the 5 sequential research phases from `demo/studies/*.md` into clean standalone HTML pages in `demo/dist/`.
   - Automatic cross-document link normalization (`01_motivations.md` -> `01-motivations.html`).
2. **6-Part Scientific Canon Layout**:
   - Problem Definition & Motivation (`01_motivations.md`)
   - Baseline & Prior Art Comparison Table (`02_literature.md`)
   - Multi-Modal Factor Graph Mermaid Diagram (`03_architecture.md`)
   - UTF-8 Box ASCII Architecture Schematics (`03_architecture.md`)
   - Empirical Benchmark Tables & Drift Reduction Analysis (`04_discussion.md`)
3. **Monograph Design System Styling**:
   - Editorial `Tinos` serif headings, `Arimo` grotesque sans UI, and `Cousine` tabular monospace.
   - Strict pure grayscale luminance scale (`#09090B` to `#FAFAFA`).
   - 3-Zone Reader Shell with navigation rail and study body.

---

## Quickstart

### 1. Build the Demo Bundle
From the repository root:
```bash
portal build --source ./demo/studies --output ./demo/dist
```

### 2. View Locally
```bash
portal serve --dir ./demo/dist --addr :8080
```
Then open `http://localhost:8080` in any web browser.
