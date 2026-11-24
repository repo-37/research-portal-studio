import { useState } from "react";

import {
  Button,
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

/** Smoke surface for the shadcn layer. Demonstrates asChild composition and Radix state. */
export default function App() {
  const [theme, setTheme] = useState("light");

  return (
    <main className="mx-auto max-w-[78ch] space-y-gutter-lg p-gutter-xl font-body">
      <h1 className="font-display text-display-lg font-semibold">Monograph component layer</h1>
      <p className="text-body-md text-muted-foreground">
        Radix primitives, shadcn structure, CVA variants, Monograph tokens.
      </p>

      <section className="flex flex-wrap items-center gap-gutter-md">
        <Button>Default</Button>
        <Button variant="outline">Outline</Button>
        <Button variant="ghost">Ghost</Button>
        <Button variant="destructive">Destructive</Button>
        <Button asChild>
          <a href="#details">Link as button</a>
        </Button>
      </section>

      <section className="flex items-center gap-gutter-md">
        <Select>
          <SelectTrigger className="w-[180px]" aria-label="Study">
            <SelectValue placeholder="Select study" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="slam">SLAM fusion</SelectItem>
            <SelectItem value="review">Literature review</SelectItem>
          </SelectContent>
        </Select>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="outline">Actions</Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            <DropdownMenuLabel>Study</DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuItem>Open</DropdownMenuItem>
            <DropdownMenuItem>Export</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>

        <Dialog>
          <DialogTrigger asChild>
            <Button variant="link">Details</Button>
          </DialogTrigger>
          <DialogContent id="details">
            <DialogHeader>
              <DialogTitle>Study details</DialogTitle>
              <DialogDescription>Radix owns focus trap and escape dismissal.</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button>Close</Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </section>

      <p className="text-label-sm text-muted-foreground">Current theme: {theme}</p>
      <Button
        variant="ghost"
        size="sm"
        onClick={() => {
          const next = theme === "light" ? "dark" : "light";
          setTheme(next);
          document.documentElement.classList.toggle("dark", next === "dark");
        }}
      >
        Toggle dark
      </Button>
    </main>
  );
}
