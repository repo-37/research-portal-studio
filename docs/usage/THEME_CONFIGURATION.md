# Global Theme & Token Configuration Guide

`research-portal-studio` governs typography, density, spacing, and structural layout through a single, declarative JSON file: `portal.theme.json`.

---

## 1. Theme Configuration File (`portal.theme.json`)

When present in the project root, the Go compiler and local MCP server read this file to synthesize global `:root` CSS custom properties. If absent, the engine falls back to its embedded default (`internal/components/theme.json`).

```json
{
  "theme": "monograph-default",
  "density": "compact",
  "typography": {
    "fontSerif": "Tinos, 'Times New Roman', serif",
    "fontSans": "Arimo, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
    "fontMono": "Cousine, 'SF Mono', Menlo, Consolas, monospace",
    "baseFontSize": "15px",
    "lineHeight": "1.6"
  },
  "layout": {
    "maxWidth": "1440px",
    "sidebarWidth": "270px",
    "inspectorWidth": "320px",
    "contentWidth": "760px",
    "radius": "2px",
    "borderWidth": "1px"
  },
  "spacingScale": {
    "dense": {
      "paddingSection": "1rem",
      "paddingCard": "0.75rem",
      "gapGrid": "0.5rem",
      "marginBlock": "0.75rem"
    },
    "compact": {
      "paddingSection": "1.5rem",
      "paddingCard": "1rem",
      "gapGrid": "1rem",
      "marginBlock": "1.25rem"
    },
    "comfortable": {
      "paddingSection": "2.5rem",
      "paddingCard": "1.5rem",
      "gapGrid": "1.5rem",
      "marginBlock": "2rem"
    }
  }
}
```

---

## 2. Built-in Spacing & Density Presets

You can toggle density globally using the `portal theme set` command:

```bash
portal theme set --density dense
```

| Density Option | Card Padding | Grid Gap | Block Margin | Typical Use Case |
|---|---|---|---|---|
| **`dense`** | `0.75rem` (12px) | `0.5rem` (8px) | `0.75rem` (12px) | High-volume benchmark tables, metrics matrices, hardware telemetries. |
| **`compact`** *(Default)* | `1.0rem` (16px) | `1.0rem` (16px) | `1.25rem` (20px) | Standard empirical research studies (SLAM fusion papers, architectural specs). |
| **`comfortable`** | `1.5rem` (24px) | `1.5rem` (24px) | `2.0rem` (32px) | Long-form reading, classical monographs, executive briefs. |

---

## 3. CSS Cascade Layer Mapping

The Go engine automatically generates CSS custom properties based on `portal.theme.json`, injecting them into `@layer tokens`:

```css
@layer reset, tokens, layout, components, editorial;

@layer tokens {
  :root {
    --font-serif: "Tinos", "Times New Roman", serif;
    --font-sans: "Arimo", sans-serif;
    --font-mono: "Cousine", monospace;

    --sidebar-w: 270px;
    --inspector-w: 320px;
    --content-max-w: 760px;

    /* Scaled by active density preset */
    --padding-section: 1.5rem;
    --padding-card: 1.0rem;
    --gap-grid: 1.0rem;
    --margin-block: 1.25rem;

    /* Monograph pure luminance grayscale scale */
    --surface-lowest: #FFFFFF;
    --surface: #FAFAFA;
    --surface-high: #E4E4E7;
    --primary: #09090B;
    --outline-variant: #E4E4E7;
  }
}
```

---

## 4. Modifying Theme via CLI or MCP

- **View Active Theme:**
  ```bash
  portal theme get
  ```
- **Update Typography:**
  ```bash
  portal theme set --font-serif "Georgia, serif"
  ```
- **Agent Authoring:** AI coding agents can query or update the theme using `get_theme` and `set_theme` tools over `portal mcp`.
