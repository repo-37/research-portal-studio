# Monograph shadcn component layer

Radix UI primitives + shadcn structure + CVA variants + `cn()` (clsx + tailwind-merge),
styled with the Monograph token palette. This directory is source for React-rendered
surfaces. It is **not** part of the Go build and does not change the single-binary
output: `cmd/portal` and `internal/components` are untouched.

## Stack

| Concern | Choice |
|---|---|
| Behavior and a11y | `@radix-ui/react-{slot,dialog,select,dropdown-menu}`, current versions (React 19 compatible) |
| Variants | `class-variance-authority` |
| Class merge | `clsx` + `tailwind-merge@2.6.0` (matches Tailwind v3) |
| Styling | Tailwind v3.4 + `tailwindcss-animate`; `data-state` / `data-side` selectors |
| Types | TypeScript, React 19 ref-as-prop in `button.tsx`, `forwardRef` in Radix composites |
| Icons | `lucide-react` |

## Components

- `src/components/ui/button.tsx` — CVA variants (`default`, `destructive`, `outline`, `ghost`, `link`), sizes, and `asChild` through Radix Slot.
- `src/components/ui/select.tsx` — full Select root, trigger, portal content, scroll buttons, group, label, item, separator.
- `src/components/ui/dialog.tsx` — overlay, focus-trapped content, header, footer, title, description, close.
- `src/components/ui/dropdown-menu.tsx` — menu, checkbox/radio items, submenu, label, separator, shortcut.
- `src/lib/utils.ts` — the single `cn()` merge point.
- `src/styles/tokens.css` — Monograph palette as shadcn channel variables.

## Design preservation

Every color in `tokens.css` is a value already shipped by `internal/components/style.css`
and `internal/components/theme.json` (zinc light/dark palette, `--radius: 2px`, Arimo /
Tinos / Cousine fonts). Only the variable names are shadcn-compatible. No raw hex or
pixel literals appear in component code.

## Commands

```sh
npm run ui:typecheck   # tsc --noEmit
npm run ui:build       # Vite production bundle into ui/dist
```

`ui/dist` is generated output and is not committed.
