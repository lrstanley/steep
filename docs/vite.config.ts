import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";
import press from "fumapress/vite";
import { fumadocsMdx } from "fumadocs-mdx/vite";

// Served from Cloudflare (see wrangler.jsonc) at https://getsteep.dev/.
export default defineConfig({
  plugins: [press({ basePath: "/", components: "./src/components/mdx.tsx" }), fumadocsMdx(), tailwindcss()],
  server: {
    host: "0.0.0.0",
  },
  preview: {
    host: "0.0.0.0",
  },
});
