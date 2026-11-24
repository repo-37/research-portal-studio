import type { Config } from "tailwindcss";
import animate from "tailwindcss-animate";

/** Tailwind v3 config. tailwind-merge is pinned to v2.6 to match this major. */
const config: Config = {
  darkMode: ["class"],
  // Paths are resolved from the repository root, where the npm scripts run.
  content: ["./ui/index.html", "./ui/src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      spacing: {
        "gutter-xs": "4px",
        "gutter-sm": "4px",
        "gutter-md": "8px",
        "gutter-lg": "12px",
        "gutter-xl": "16px",
      },
      fontSize: {
        "label-sm": ["11px", "14px"],
        "label-md": ["13px", "18px"],
        "body-md": ["13px", "18px"],
        "headline-lg": ["18px", "24px"],
        "display-lg": ["26px", "32px"],
      },
      colors: {
        background: "hsl(var(--background) / <alpha-value>)",
        foreground: "hsl(var(--foreground) / <alpha-value>)",
        card: {
          DEFAULT: "hsl(var(--card) / <alpha-value>)",
          foreground: "hsl(var(--card-foreground) / <alpha-value>)",
        },
        popover: {
          DEFAULT: "hsl(var(--popover) / <alpha-value>)",
          foreground: "hsl(var(--popover-foreground) / <alpha-value>)",
        },
        primary: {
          DEFAULT: "hsl(var(--primary) / <alpha-value>)",
          foreground: "hsl(var(--primary-foreground) / <alpha-value>)",
        },
        secondary: {
          DEFAULT: "hsl(var(--secondary) / <alpha-value>)",
          foreground: "hsl(var(--secondary-foreground) / <alpha-value>)",
        },
        muted: {
          DEFAULT: "hsl(var(--muted) / <alpha-value>)",
          foreground: "hsl(var(--muted-foreground) / <alpha-value>)",
        },
        accent: {
          DEFAULT: "hsl(var(--accent) / <alpha-value>)",
          foreground: "hsl(var(--accent-foreground) / <alpha-value>)",
        },
        destructive: {
          DEFAULT: "hsl(var(--destructive) / <alpha-value>)",
          foreground: "hsl(var(--destructive-foreground) / <alpha-value>)",
        },
        border: "hsl(var(--border) / <alpha-value>)",
        input: "hsl(var(--input) / <alpha-value>)",
        ring: "hsl(var(--ring) / <alpha-value>)",
      },
      borderRadius: {
        sm: "calc(var(--radius) - 1px)",
        DEFAULT: "var(--radius)",
        md: "var(--radius)",
        lg: "calc(var(--radius) + 1px)",
      },
      fontFamily: {
        sans: ["Arimo", "-apple-system", "BlinkMacSystemFont", "Segoe UI", "Roboto", "sans-serif"],
        body: ["Arimo", "-apple-system", "BlinkMacSystemFont", "Segoe UI", "Roboto", "sans-serif"],
        label: ["Arimo", "-apple-system", "BlinkMacSystemFont", "Segoe UI", "Roboto", "sans-serif"],
        title: ["Arimo", "-apple-system", "BlinkMacSystemFont", "Segoe UI", "Roboto", "sans-serif"],
        serif: ["Tinos", "Times New Roman", "serif"],
        display: ["Tinos", "Times New Roman", "serif"],
        headline: ["Tinos", "Times New Roman", "serif"],
        mono: ["Cousine", "SF Mono", "Menlo", "Consolas", "monospace"],
      },
    },
  },
  plugins: [animate],
};

export default config;
