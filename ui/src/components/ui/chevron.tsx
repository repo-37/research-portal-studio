import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

/**
 * Dropdown Chevron Style Exploration Suite
 * Demonstrates 5 architectural variants for dropdown indicators:
 * 1. default: Standard geometric outline chevron (Lucide style)
 * 2. classic: Academic typographic glyph (ASCII caret / unicode arrow)
 * 3. solid: Filled micro-triangle (classical publishing indicator)
 * 4. minimal: Subtle corner tick (ultra-clean minimalist indicator)
 * 5. animated: Smooth 180-degree state rotation indicator keyed to data-state
 */
export const chevronVariants = cva(
  "inline-block shrink-0 transition-transform duration-200 ease-out",
  {
    variants: {
      variant: {
        default: "opacity-60 group-hover:opacity-100",
        classic: "font-mono text-[11px] leading-none opacity-50 group-hover:opacity-100 select-none",
        solid: "opacity-70 group-hover:opacity-100",
        minimal: "opacity-40 group-hover:opacity-90",
        animated: "opacity-60 transition-transform duration-200 group-data-[state=open]:rotate-180",
      },
      size: {
        sm: "h-3 w-3",
        default: "h-3.5 w-3.5",
        lg: "h-4 w-4",
      },
      side: {
        down: "",
        up: "rotate-180",
        right: "-rotate-90",
        left: "rotate-90",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
      side: "down",
    },
  }
);

export type ChevronVariantProps = VariantProps<typeof chevronVariants>;

export interface ChevronProps
  extends React.HTMLAttributes<HTMLElement>,
    ChevronVariantProps {
  open?: boolean;
}

export function Chevron({
  variant = "default",
  size = "default",
  side = "down",
  open,
  className,
  ...props
}: ChevronProps) {
  const rotationClass = open ? "rotate-180" : "";

  if (variant === "classic") {
    return (
      <span
        aria-hidden="true"
        className={cn(chevronVariants({ variant, size, side }), rotationClass, className)}
        {...props}
      >
        {side === "right" ? "›" : side === "up" || open ? "▴" : "▾"}
      </span>
    );
  }

  if (variant === "solid") {
    return (
      <svg
        aria-hidden="true"
        viewBox="0 0 16 16"
        fill="currentColor"
        className={cn(chevronVariants({ variant, size, side }), rotationClass, className)}
        {...(props as React.SVGAttributes<SVGSVGElement>)}
      >
        <path d="M4.5 6L8 10.5L11.5 6H4.5Z" />
      </svg>
    );
  }

  if (variant === "minimal") {
    return (
      <svg
        aria-hidden="true"
        viewBox="0 0 16 16"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        className={cn(chevronVariants({ variant, size, side }), rotationClass, className)}
        {...(props as React.SVGAttributes<SVGSVGElement>)}
      >
        <path d="M5 6.5L8 9.5L11 6.5" />
      </svg>
    );
  }

  // Default outline chevron
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={cn(chevronVariants({ variant, size, side }), rotationClass, className)}
      {...(props as React.SVGAttributes<SVGSVGElement>)}
    >
      <polyline points="6 9 12 15 18 9" />
    </svg>
  );
}
