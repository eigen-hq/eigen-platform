// Logos of open source projects, for apps and their containers: our own SVG
// in logos/ first, then the project's mark from simple-icons (CC0) in its
// brand color. Found by Helm chart, image or name; without one the caller
// shows initials or an icon (Logo.svelte).
import {
  siAlpinelinux,
  siAngular,
  siAnsible,
  siAnthropic,
  siApachekafka,
  siApachemaven,
  siAstro,
  siBun,
  siCelery,
  siCloudflare,
  siComposer,
  siCss,
  siDart,
  siDebian,
  siDeno,
  siDjango,
  siDocker,
  siDotenv,
  siDotnet,
  siDrizzle,
  siElixir,
  siEslint,
  siExpress,
  siFastapi,
  siFedora,
  siFlask,
  siFlutter,
  siGit,
  siGithub,
  siGithubactions,
  siGnubash,
  siGo,
  siGradle,
  siGraphql,
  siGunicorn,
  siHelm,
  siHtml5,
  siJavascript,
  siJitsi,
  siJson,
  siKotlin,
  siKubernetes,
  siLaravel,
  siLivekit,
  siLua,
  siMailgun,
  siMake,
  siMarkdown,
  siMeilisearch,
  siNatsdotio,
  siNestjs,
  siNextdotjs,
  siNpm,
  siNuxt,
  siOllama,
  siOpenjdk,
  siPnpm,
  siPocketbase,
  siPoetry,
  siPrettier,
  siPrisma,
  siQdrant,
  siReact,
  siRedhat,
  siRemix,
  siResend,
  siRuby,
  siRubyonrails,
  siRust,
  siSass,
  siSentry,
  siSolid,
  siSpring,
  siSqlite,
  siStripe,
  siSupabase,
  siSvelte,
  siSwift,
  siTailwindcss,
  siTemporal,
  siTerraform,
  siToml,
  siTypescript,
  siUbuntu,
  siVite,
  siVuedotjs,
  siWebrtc,
  siYaml,
  siYarn,
  siZig,
  siPypi,
  siRubygems,
  siNuget,
  siClaude,
  siClaudecode,
  siGithubcopilot,
  siGooglegemini,
  siJetbrains,
  siMistralai,
  siOpencode,
  siPerplexity,
  siZedindustries,
  siDeepseek,
  siHuggingface,
  siOpenrouter,
  siOvh,
  siScaleway,
  siAdguard,
  siApache,
  siAuthentik,
  siBitwarden,
  siBookstack,
  siCaddy,
  siClickhouse,
  siCollaboraonline,
  siDirectus,
  siDiscord,
  siDiscourse,
  siElasticsearch,
  siExcalidraw,
  siForgejo,
  siFreshrss,
  siGhost,
  siGitea,
  siGitlab,
  siGooglechat,
  siGrafana,
  siHaproxy,
  siHedgedoc,
  siHomeassistant,
  siIfttt,
  siImmich,
  siInfluxdb,
  siJellyfin,
  siKeycloak,
  siMariadb,
  siMastodon,
  siMatomo,
  siMatrix,
  siMattermost,
  siMetabase,
  siMinio,
  siMongodb,
  siMysql,
  siN8n,
  siNextcloud,
  siNginx,
  siNodedotjs,
  siNtfy,
  siOdoo,
  siOnlyoffice,
  siOpensearch,
  siOpsgenie,
  siOutline,
  siPagerduty,
  siPaperlessngx,
  siPenpot,
  siPhp,
  siPihole,
  siPlausibleanalytics,
  siPostgresql,
  siPrometheus,
  siPushbullet,
  siPython,
  siRabbitmq,
  siRedis,
  siRocketdotchat,
  siSeafile,
  siSignal,
  siSyncthing,
  siTelegram,
  siTraefikproxy,
  siUmami,
  siUptimekuma,
  siVaultwarden,
  siWikidotjs,
  siWordpress,
  siZulip,
  siBackblaze,
  siDigitalocean,
  siDuckduckgo,
  siGmail,
  siGoogle,
  siGooglecloud,
  siHetzner,
  siIonos,
  siLetsencrypt,
  siProtonmail,
  siSearxng,
  siSynology,
  siWasabi,
  siWikipedia,
  siZoho,
  siBrevo,
  siMailbox,
  siMailtrap,
  siGmx,
  siNetcup,
  siContabo,
  siInfomaniak,
  siExoscale,
  siTuta,
  siVultr,
} from "simple-icons";

const files = import.meta.glob("./logos/*.svg", {
  eager: true,
  query: "?url",
  import: "default",
}) as Record<string, string>;
const urls = new Map(
  Object.entries(files).map(([path, url]) => [
    path.slice("./logos/".length, -".svg".length),
    url,
  ]),
);

const brands = new Map(
  [
    siAdguard,
    siApache,
    siAuthentik,
    siBitwarden,
    siBookstack,
    siCaddy,
    siClickhouse,
    siCollaboraonline,
    siDirectus,
    siDiscourse,
    siElasticsearch,
    siExcalidraw,
    siForgejo,
    siFreshrss,
    siGhost,
    siGitea,
    siGitlab,
    siGrafana,
    siHaproxy,
    siHedgedoc,
    siHomeassistant,
    siImmich,
    siInfluxdb,
    siJellyfin,
    siKeycloak,
    siMariadb,
    siMastodon,
    siMatomo,
    siMatrix,
    siMattermost,
    siMetabase,
    siMinio,
    siMongodb,
    siMysql,
    siN8n,
    siNextcloud,
    siNginx,
    siNodedotjs,
    siOdoo,
    siOnlyoffice,
    siOpensearch,
    siOutline,
    siPaperlessngx,
    siPenpot,
    siPhp,
    siPihole,
    siPlausibleanalytics,
    siPostgresql,
    siPrometheus,
    siPython,
    siRabbitmq,
    siRedis,
    siRocketdotchat,
    siSeafile,
    siSyncthing,
    siTraefikproxy,
    siUmami,
    siUptimekuma,
    siVaultwarden,
    siWikidotjs,
    siWordpress,
    // Services the cell's warnings go to (E-267).
    siDiscord,
    siGooglechat,
    siIfttt,
    siNtfy,
    siOpsgenie,
    siPagerduty,
    siPushbullet,
    siSignal,
    siTelegram,
    siZulip,
    // What a deploy's source is made of: services and base images, languages
    // and frameworks, tools and the files that name them.
    siAlpinelinux,
    siAngular,
    siAnsible,
    siAnthropic,
    siApachekafka,
    siApachemaven,
    siAstro,
    siBun,
    siCelery,
    siCloudflare,
    siComposer,
    siCss,
    siDart,
    siDebian,
    siDeno,
    siDjango,
    siDocker,
    siDotenv,
    siDotnet,
    siDrizzle,
    siElixir,
    siEslint,
    siExpress,
    siFastapi,
    siFedora,
    siFlask,
    siFlutter,
    siGit,
    siGithub,
    siGithubactions,
    siGnubash,
    siGo,
    siGradle,
    siGraphql,
    siGunicorn,
    siHelm,
    siHtml5,
    siJavascript,
    siJitsi,
    siJson,
    siKotlin,
    siKubernetes,
    siLaravel,
    siLivekit,
    siLua,
    siMailgun,
    siMake,
    siMarkdown,
    siMeilisearch,
    siNatsdotio,
    siNestjs,
    siNextdotjs,
    siNpm,
    siNuxt,
    siOllama,
    siOpenjdk,
    siPnpm,
    siPocketbase,
    siPoetry,
    siPrettier,
    siPrisma,
    siQdrant,
    siReact,
    siRedhat,
    siRemix,
    siResend,
    siRuby,
    siRubyonrails,
    siRust,
    siSass,
    siSentry,
    siSolid,
    siSpring,
    siSqlite,
    siStripe,
    siSupabase,
    siSvelte,
    siSwift,
    siTailwindcss,
    siTemporal,
    siTerraform,
    siToml,
    siTypescript,
    siUbuntu,
    siVite,
    siVuedotjs,
    siWebrtc,
    siYaml,
    siYarn,
    siZig,
    // The registries packages are from (E-463).
    siPypi,
    siRubygems,
    siNuget,
    // People's own assistants (E-423): the rest are files in logos/.
    siClaude,
    siClaudecode,
    siGithubcopilot,
    siGooglegemini,
    siJetbrains,
    siMistralai,
    siOpencode,
    siPerplexity,
    siZedindustries,
    // Model providers (E-485).
    siDeepseek,
    siHuggingface,
    siOpenrouter,
    siOvh,
    siScaleway,
    // Where data leaves the cell for (E-511): backup targets, mail, search
    // and certificates.
    siBackblaze,
    siDigitalocean,
    siDuckduckgo,
    siGmail,
    siGoogle,
    siGooglecloud,
    siHetzner,
    siIonos,
    siLetsencrypt,
    siProtonmail,
    siSearxng,
    siSynology,
    siWasabi,
    siWikipedia,
    siZoho,
    siBrevo,
    siMailbox,
    siMailtrap,
    siGmx,
    siNetcup,
    siContabo,
    siInfomaniak,
    siExoscale,
    siTuta,
    siVultr,
  ].map((i) => [i.slug, { path: i.path, hex: i.hex, title: i.title }]),
);

// Names images and charts use for a project whose mark is filed otherwise.
const alias: Record<string, string> = {
  postgres: "postgresql",
  pgvector: "postgresql",
  postgis: "postgresql",
  traefik: "traefikproxy",
  node: "nodedotjs",
  nodejs: "nodedotjs",
  httpd: "apache",
  wikijs: "wikidotjs",
  plausible: "plausibleanalytics",
  rocketchat: "rocketdotchat",
  golang: "go",
  mistral: "mistralai",
  gemini: "googlegemini",
  ovhcloud: "ovh",
  alpine: "alpinelinux",
  eclipsetemurin: "openjdk",
  temurin: "openjdk",
  amazoncorretto: "openjdk",
  java: "openjdk",
  aspnet: "dotnet",
  sdk: "dotnet",
  rails: "rubyonrails",
  vue: "vuedotjs",
  next: "nextdotjs",
  nextjs: "nextdotjs",
  nats: "natsdotio",
  kafka: "apachekafka",
  maven: "apachemaven",
  bash: "gnubash",
  ts: "typescript",
  js: "javascript",
  k8s: "kubernetes",
  minioadmin: "minio",
  mongo: "mongodb",
  elastic: "elasticsearch",
  keycloakx: "keycloak",
  oven: "bun",
  denoland: "deno",
  hashicorp: "terraform",
  ollamaai: "ollama",
};

export type Mark =
  { url: string } | { path: string; hex: string; title?: string };

/** One name as logos are filed: lowercase letters and digits only. */
const norm = (k: string) => {
  const n = k.toLowerCase().replace(/[^a-z0-9]/g, "");
  return alias[n] ?? n;
};

/** The project an image is of: its last path segment without tag or digest. */
export const imageKey = (ref: string) =>
  ref.split("/").pop()?.split(/[:@]/)[0] ?? "";

type Source = { helm?: { chart?: string }; image?: { repository?: string } };

/** The names an app's logo may be filed under, most specific first. */
export function logoKeys(app: { name: string; spec?: unknown }): string[] {
  const source = (app.spec as { source?: Source } | undefined)?.source;
  return [
    source?.helm?.chart,
    source?.image?.repository && imageKey(source.image.repository),
    app.name,
  ].filter((k): k is string => !!k);
}

/** The first logo filed under one of the names, if the console has one. */
export function mark(keys: string[]): Mark | undefined {
  for (const k of keys.map(norm)) {
    const url = urls.get(k);
    if (url) return { url };
    const brand = brands.get(k);
    if (brand) return brand;
  }
}

// Parts of an image's name that say how it is built, not what it is.
const flavor =
  /[-_](server|alpine|slim|oss|ce|ee|community|enterprise|bookworm|bullseye|jammy|noble|distroless|static|base|runtime|app|web|api|core)$/;

/**
 * The names an image's logo may be filed under, most specific first: its
 * name (livekit-server, then livekit), and the namespace that publishes it
 * (livekit/egress: livekit).
 */
export function imageKeys(ref: string): string[] {
  const parts = ref.split(/[:@]/)[0]!.split("/");
  const name = parts.at(-1) ?? "";
  const out = [name];
  for (let n = name; flavor.test(n);) out.push((n = n.replace(flavor, "")));
  out.push(name.split(/[-_.]/)[0]!);
  // A registry's host (ghcr.io) names no project; the namespace may.
  if (parts.length > 1 && !parts.at(-2)!.includes(".")) out.push(parts.at(-2)!);
  return [...new Set(out.filter(Boolean))];
}

/** The names a Compose service's logo may be filed under: its image's, its own, else Docker's for one built here. */
export const serviceKeys = (s: { name: string; image?: string }) =>
  s.image ? [...imageKeys(s.image), s.name] : [s.name, "docker"];

/** A file's logo by its name, then its kind: Docker for a Dockerfile, Go for go.mod. */
const fileNames: [RegExp, string][] = [
  [
    /^(Dockerfile|Containerfile)([.-][\w.-]+)?$|\.dockerfile$|^\.dockerignore$/i,
    "docker",
  ],
  [/^(docker-)?compose([.-][\w.-]+)?\.ya?ml$/i, "docker"],
  [/^package(-lock)?\.json$|^\.npmrc$/, "npm"],
  [/^pnpm-(lock|workspace)\.yaml$/, "pnpm"],
  [/^yarn\.lock$|^\.yarnrc/, "yarn"],
  [/^bun\.lockb?$|^bunfig\.toml$/, "bun"],
  [/^deno\.jsonc?$/, "deno"],
  [/^tsconfig.*\.json$/, "typescript"],
  [/^go\.(mod|sum|work)$/, "go"],
  [/^Cargo\.(toml|lock)$/, "rust"],
  [/^poetry\.lock$/, "poetry"],
  [
    /^(pyproject\.toml|requirements.*\.txt|Pipfile(\.lock)?|setup\.py|uv\.lock)$/,
    "python",
  ],
  [/^Gemfile(\.lock)?$|^Rakefile$|^\.ruby-version$/, "ruby"],
  [/^composer\.(json|lock)$/, "composer"],
  [/^artisan$/, "laravel"],
  [/^(pom\.xml|mvnw)$/, "apachemaven"],
  [/^(build|settings)\.gradle(\.kts)?$|^gradlew$/, "gradle"],
  [/^mix\.exs$/, "elixir"],
  [/^\.env(\..*)?$|\.env$/, "dotenv"],
  [/^Caddyfile/, "caddy"],
  [/^nginx.*\.conf$|\.nginx$/, "nginx"],
  [/^(GNU)?[Mm]akefile$|\.mk$/, "make"],
  [/^\.git(ignore|attributes|modules)$/, "git"],
  [/^\.gitlab-ci\.ya?ml$/, "gitlab"],
  [/^vite\.config\./, "vite"],
  [/^svelte\.config\./, "svelte"],
  [/^next\.config\./, "nextdotjs"],
  [/^nuxt\.config\./, "nuxt"],
  [/^astro\.config\./, "astro"],
  [/^tailwind\.config\./, "tailwindcss"],
  [/^(\.eslintrc.*|eslint\.config\..*)$/, "eslint"],
  [/^\.prettierrc.*$|^prettier\.config\./, "prettier"],
  [/\.prisma$/, "prisma"],
  [/^drizzle\.config\./, "drizzle"],
  [/^(Chart|values)\.ya?ml$/, "helm"],
  [/\.tf$|\.tfvars$/, "terraform"],
  [/^livekit.*\.ya?ml$/, "livekit"],
];
const fileExts: Record<string, string> = {
  ts: "typescript",
  tsx: "typescript",
  mts: "typescript",
  cts: "typescript",
  js: "javascript",
  jsx: "javascript",
  mjs: "javascript",
  cjs: "javascript",
  svelte: "svelte",
  vue: "vuedotjs",
  astro: "astro",
  py: "python",
  go: "go",
  rs: "rust",
  rb: "ruby",
  php: "php",
  java: "openjdk",
  kt: "kotlin",
  kts: "kotlin",
  cs: "dotnet",
  csproj: "dotnet",
  fs: "dotnet",
  swift: "swift",
  dart: "dart",
  ex: "elixir",
  exs: "elixir",
  lua: "lua",
  zig: "zig",
  sh: "gnubash",
  bash: "gnubash",
  zsh: "gnubash",
  yml: "yaml",
  yaml: "yaml",
  json: "json",
  jsonc: "json",
  toml: "toml",
  md: "markdown",
  mdx: "markdown",
  html: "html5",
  css: "css",
  scss: "sass",
  sass: "sass",
  graphql: "graphql",
  gql: "graphql",
  sqlite: "sqlite",
  db: "sqlite",
};

/** The logo of a file in a source: by its name, then its extension. */
export function fileMark(path: string): Mark | undefined {
  const base = path.split("/").pop() ?? "";
  if (/^\.github\//.test(path) || path.includes("/.github/"))
    return mark([/workflows\//.test(path) ? "githubactions" : "github"]);
  for (const [re, key] of fileNames) if (re.test(base)) return mark([key]);
  const ext = base.includes(".") ? base.split(".").pop()!.toLowerCase() : "";
  return fileExts[ext] ? mark([fileExts[ext]]) : undefined;
}

/** What a source is written in and built with, by the files it has, in the order people know them. */
const stacks: [RegExp, string, string][] = [
  [/(^|\/)go\.mod$/, "go", "Go"],
  [/(^|\/)Cargo\.toml$/, "rust", "Rust"],
  [
    /(^|\/)(pyproject\.toml|requirements.*\.txt|Pipfile|setup\.py)$/,
    "python",
    "Python",
  ],
  [/(^|\/)manage\.py$/, "django", "Django"],
  [/(^|\/)Gemfile$/, "ruby", "Ruby"],
  [/(^|\/)config\/application\.rb$/, "rubyonrails", "Rails"],
  [/(^|\/)composer\.json$/, "php", "PHP"],
  [/(^|\/)artisan$/, "laravel", "Laravel"],
  [/(^|\/)(pom\.xml|build\.gradle(\.kts)?)$/, "openjdk", "Java"],
  [/\.csproj$/, "dotnet", ".NET"],
  [/(^|\/)mix\.exs$/, "elixir", "Elixir"],
  [/(^|\/)package\.json$/, "nodedotjs", "Node.js"],
  [/(^|\/)deno\.jsonc?$/, "deno", "Deno"],
  [/(^|\/)bun\.lockb?$/, "bun", "Bun"],
  [/(^|\/)tsconfig.*\.json$/, "typescript", "TypeScript"],
  [/(^|\/)next\.config\./, "nextdotjs", "Next.js"],
  [/(^|\/)nuxt\.config\./, "nuxt", "Nuxt"],
  [/(^|\/)svelte\.config\./, "svelte", "Svelte"],
  [/(^|\/)astro\.config\./, "astro", "Astro"],
  [/(^|\/)vite\.config\./, "vite", "Vite"],
  [/(^|\/)tailwind\.config\./, "tailwindcss", "Tailwind CSS"],
  [/(^|\/)schema\.prisma$/, "prisma", "Prisma"],
  [/(^|\/)pubspec\.yaml$/, "flutter", "Flutter"],
];

type Stack = { key: string; title: string; mark: Mark };

/** The languages and frameworks a source's paths show, each once. */
export function stackOf(paths: string[]): Stack[] {
  const out: Stack[] = [];
  for (const [re, key, title] of stacks) {
    const m = mark([key]);
    if (
      m &&
      paths.some(
        (p) => re.test(p) && !/(^|\/)(node_modules|vendor|\.git)\//.test(p),
      )
    )
      out.push({ key, title, mark: m });
  }
  return out;
}

/**
 * The color a mark is drawn in without a tile: its brand color, unless it
 * is so dark or so light that one of the tones loses it, then the text's.
 */
const lightness = (hex: string) => {
  const [r, g, b] = [0, 2, 4].map(
    (i) => parseInt(hex.slice(i, i + 2), 16) / 255,
  ) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
export function inkOf(hex: string): string {
  const l = lightness(hex);
  // A dark navy or green is lost on dark; a pure red as dark by this measure still glows.
  const dull = l < 0.2 && Math.max(...[0, 2, 4].map((i) => parseInt(hex.slice(i, i + 2), 16))) < 0x80;
  return l < 0.12 || dull || l > 0.8 ? "currentColor" : `#${hex}`;
}

/** A mark's color on the light logo tile: a white brand color (LiveKit's) turns dark there. */
export const onTile = (hex: string) =>
  lightness(hex) > 0.8 ? "#22212b" : `#${hex}`;

/** The mark of where an app comes from: the host of its repository, Docker for an image or a Compose file, Git for another host. */
export function sourceMark(kind: string, url = ""): Mark | undefined {
  if (kind === "image" || kind === "compose") return mark(["docker"]);
  if (kind !== "git") return undefined;
  if (/github\.com/i.test(url)) return mark(["github"]);
  if (/gitlab/i.test(url)) return mark(["gitlab"]);
  if (/codeberg|forgejo/i.test(url)) return mark(["forgejo"]);
  if (/gitea/i.test(url)) return mark(["gitea"]);
  return mark(["git"]);
}
