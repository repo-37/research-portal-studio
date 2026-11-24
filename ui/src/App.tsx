import { useState } from "react";

import {
  Button,
  Chevron,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui";

/** Smoke surface for the shadcn layer and chevron style exploration. */
export default function App() {
  const [theme, setTheme] = useState("light");
  const [dropdownOpen, setDropdownOpen] = useState(false);

  return (
    <main className="mx-auto max-w-[84ch] space-y-gutter-lg p-gutter-xl font-body">
      <header className="space-y-1 border-b border-border pb-4">
        <h1 className="font-display text-display-lg font-semibold">Monograph Component Layer</h1>
        <p className="text-body-md text-muted-foreground">
          Radix primitives, shadcn structure, CVA variants, Monograph academic tokens.
        </p>
      </header>

      {/* SECTION 1: BUTTONS */}
      <section className="space-y-2">
        <h2 className="font-mono text-mono-sm uppercase tracking-wider text-muted-foreground">Buttons</h2>
        <div className="flex flex-wrap items-center gap-gutter-md">
          <Button>Default</Button>
          <Button variant="outline">Outline</Button>
          <Button variant="ghost">Ghost</Button>
          <Button variant="destructive">Destructive</Button>
          <Button asChild>
            <a href="#details">Link as button</a>
          </Button>
        </div>
      </section>

      {/* SECTION 2: DROPDOWN CHEVRON STYLE EXPLORATION */}
      <section className="space-y-3 rounded border border-border p-4 bg-card">
        <div className="space-y-1">
          <h2 className="font-mono text-mono-sm uppercase tracking-wider text-muted-foreground">
            Dropdown Chevron Style Exploration
          </h2>
          <p className="text-label-sm text-muted-foreground">
            Comparison of 5 indicator treatments tailored for high-density academic and system dashboards.
          </p>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 pt-2">
          {/* Style 1: Modern Outline (Lucide / Radix default) */}
          <div className="space-y-1.5 border border-border rounded p-3 bg-background">
            <span className="font-mono text-[11px] text-muted-foreground uppercase">1. Modern Outline</span>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" size="sm" className="w-full justify-between group">
                  <span>Options</span>
                  <Chevron variant="default" size="default" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                <DropdownMenuItem>Inspect Study</DropdownMenuItem>
                <DropdownMenuItem>Raw Markdown</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
            <p className="text-[11px] text-muted-foreground">Standard 1.5px stroke outline</p>
          </div>

          {/* Style 2: Academic Typographic Glyphs */}
          <div className="space-y-1.5 border border-border rounded p-3 bg-background">
            <span className="font-mono text-[11px] text-muted-foreground uppercase">2. Academic Glyph</span>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" size="sm" className="w-full justify-between group font-serif">
                  <span>Track Selection</span>
                  <Chevron variant="classic" size="sm" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                <DropdownMenuItem>Foundation</DropdownMenuItem>
                <DropdownMenuItem>Experiments</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
            <p className="text-[11px] text-muted-foreground">Monospace glyph caret (▾/▴)</p>
          </div>

          {/* Style 3: Classical Solid Triangle */}
          <div className="space-y-1.5 border border-border rounded p-3 bg-background">
            <span className="font-mono text-[11px] text-muted-foreground uppercase">3. Solid Micro-Triangle</span>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" size="sm" className="w-full justify-between group">
                  <span>Artifacts</span>
                  <Chevron variant="solid" size="sm" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                <DropdownMenuItem>ANALYSIS.md</DropdownMenuItem>
                <DropdownMenuItem>VERIFICATION.md</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
            <p className="text-[11px] text-muted-foreground">Solid micro-triangle glyph</p>
          </div>

          {/* Style 4: Minimalist Hairline Tick */}
          <div className="space-y-1.5 border border-border rounded p-3 bg-background">
            <span className="font-mono text-[11px] text-muted-foreground uppercase">4. Minimalist Tick</span>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" size="sm" className="w-full justify-between group">
                  <span>Filter Phase</span>
                  <Chevron variant="minimal" size="default" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                <DropdownMenuItem>Phase 01: Core</DropdownMenuItem>
                <DropdownMenuItem>Phase 02: Execution</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
            <p className="text-[11px] text-muted-foreground">Subtle rounded tick corner</p>
          </div>

          {/* Style 5: Smooth Animated Rotator */}
          <div className="space-y-1.5 border border-border rounded p-3 bg-background sm:col-span-2 lg:col-span-1">
            <span className="font-mono text-[11px] text-muted-foreground uppercase">5. Animated Rotator</span>
            <DropdownMenu onOpenChange={setDropdownOpen}>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" size="sm" className="w-full justify-between group">
                  <span>Interactive</span>
                  <Chevron variant="default" size="default" open={dropdownOpen} />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                <DropdownMenuItem>State: Open</DropdownMenuItem>
                <DropdownMenuItem>Dismiss to Rotate</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
            <p className="text-[11px] text-muted-foreground">200ms ease-out 180° rotation</p>
          </div>
        </div>
      </section>

      {/* SECTION 3: CORE PRIMITIVES */}
      <section className="space-y-2">
        <h2 className="font-mono text-mono-sm uppercase tracking-wider text-muted-foreground">Select & Dialog</h2>
        <div className="flex items-center gap-gutter-md">
          <Select>
            <SelectTrigger className="w-[180px]" aria-label="Study">
              <SelectValue placeholder="Select study" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="slam">SLAM fusion</SelectItem>
              <SelectItem value="review">Literature review</SelectItem>
            </SelectContent>
          </Select>

          <Dialog>
            <DialogTrigger asChild>
              <Button variant="link">Study Details</Button>
            </DialogTrigger>
            <DialogContent id="details">
              <DialogHeader>
                <DialogTitle>Study Details</DialogTitle>
                <DialogDescription>Radix UI accessibility and focus trap active.</DialogDescription>
              </DialogHeader>
              <DialogFooter>
                <Button>Close</Button>
              </DialogFooter>
            </DialogContent>
          </Dialog>
        </div>
      </section>

      <div className="pt-4 border-t border-border flex items-center justify-between">
        <p className="text-label-sm text-muted-foreground">Active theme: {theme}</p>
        <Button
          variant="outline"
          size="sm"
          onClick={() => {
            const next = theme === "light" ? "dark" : "light";
            setTheme(next);
            document.documentElement.classList.toggle("dark", next === "dark");
          }}
        >
          Toggle Dark Mode
        </Button>
      </div>
    </main>
  );
}
