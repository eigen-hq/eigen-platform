// @ts-check
import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import { readFileSync } from "node:fs";

// The docs for customers. pages.mjs writes the pages from docs/setup and
// docs/guide; the workflow docs.yml puts the site on GitHub Pages, away from
// any server of ours: who restores a lost server can still read it.
export default defineConfig({
  site: "https://get.eigen-platform.com",
  base: "/docs",
  trailingSlash: "always",
  devToolbar: { enabled: false },
  integrations: [
    starlight({
      title: "Eigen",
      logo: { light: "./src/mark.svg", dark: "./src/mark-dark.svg" },
      favicon: "/favicon.svg",
      locales: { root: { label: "English", lang: "en" }, de: { label: "Deutsch", lang: "de" } },
      social: [{ icon: "github", label: "GitHub", href: "https://github.com/eigen-hq/eigen-platform" }],
      customCss: ["@fontsource-variable/plus-jakarta-sans", "./src/styles/site.css"],
      components: { PageTitle: "./src/components/PageTitle.astro", Head: "./src/components/Head.astro" },
      sidebar: JSON.parse(readFileSync(new URL("./src/sidebar.json", import.meta.url), "utf8")),
      tableOfContents: { minHeadingLevel: 2, maxHeadingLevel: 2 },
      expressiveCode: { defaultProps: { frame: "none", wrap: true }, themes: ["github-dark-default", "github-light-default"], styleOverrides: { borderRadius: "12px", frames: { shadowColor: "transparent" } } },
    }),
  ],
});
