const path = require("node:path");

// Tailwind resolves its config from the process cwd (the repo root), so point
// it at this directory's config explicitly instead of relying on discovery.
module.exports = {
  plugins: {
    tailwindcss: { config: path.join(__dirname, "tailwind.config.ts") },
    autoprefixer: {},
  },
};
