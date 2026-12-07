// A company's own office suite as the mock's deploy source: a repository
// with a Compose file of twelve services (three of them optional), three Dockerfiles and many
// variables, as the platform reads it (scan) and as the console shows its
// files (tree, contents).
import type { components } from "../src/lib/api/schema";

type S = components["schemas"];

export const OFFICE_REPO = "https://github.com/eigen-hq/office";

const compose = `name: eigen-office

services:
  web:
    image: ghcr.io/eigen-hq/office-web:2.4.0
    build: ./apps/web
    environment:
      PUBLIC_URL: \${PUBLIC_URL}
      API_URL: http://api:8080
      COLLAB_URL: ws://collab:4000
    depends_on: [api, collab]

  api:
    image: ghcr.io/eigen-hq/office-api:2.4.0
    build: ./apps/api
    environment:
      DATABASE_URL: postgres://office:\${POSTGRES_PASSWORD}@postgres:5432/office
      REDIS_URL: redis://valkey:6379
      S3_ENDPOINT: http://minio:9000
      S3_BUCKET: office
      S3_ACCESS_KEY: \${MINIO_ROOT_USER}
      S3_SECRET_KEY: \${MINIO_ROOT_PASSWORD}
      SMTP_HOST: mail
      IMAP_HOST: mail
      STALWART_URL: http://mail:8080
      STALWART_ADMIN_PASSWORD: \${STALWART_ADMIN_PASSWORD}
      LIVEKIT_URL: ws://livekit:7880
      LIVEKIT_API_KEY: \${LIVEKIT_API_KEY}
      LIVEKIT_API_SECRET: \${LIVEKIT_API_SECRET}
      SESSION_SECRET: \${SESSION_SECRET}
      OIDC_ISSUER: \${OIDC_ISSUER}
      OIDC_CLIENT_ID: \${OIDC_CLIENT_ID}
      OIDC_CLIENT_SECRET: \${OIDC_CLIENT_SECRET}
    depends_on: [postgres, valkey, minio, mail, livekit]

  collab:
    image: ghcr.io/eigen-hq/office-collab:2.4.0
    build: ./apps/collab
    environment:
      COLLAB_SECRET: \${COLLAB_SECRET}
      REDIS_URL: redis://valkey:6379
    depends_on: [valkey]

  postgres:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: office
      POSTGRES_DB: office
      POSTGRES_PASSWORD: \${POSTGRES_PASSWORD}
    volumes:
      - postgres-data:/var/lib/postgresql/data
      - ./deploy/postgres/init.sql:/docker-entrypoint-initdb.d/init.sql:ro

  valkey:
    image: valkey/valkey:8-alpine
    volumes:
      - valkey-data:/data

  minio:
    image: minio/minio:RELEASE.2025-09-07T16-13-09Z
    command: server /data --console-address :9001
    environment:
      MINIO_ROOT_USER: \${MINIO_ROOT_USER}
      MINIO_ROOT_PASSWORD: \${MINIO_ROOT_PASSWORD}
    volumes:
      - minio-data:/data

  mail:
    image: stalwartlabs/stalwart:v0.13
    ports:
      - "25:25"
      - "587:587"
      - "993:993"
    volumes:
      - mail-data:/opt/stalwart
      - ./deploy/stalwart/config.toml:/opt/stalwart/etc/config.toml:ro

  livekit:
    image: livekit/livekit-server:v1.9.1
    command: --config /etc/livekit.yaml
    ports:
      - "7881:7881"
      - "7882:7882/udp"
    volumes:
      - ./deploy/livekit.yaml:/etc/livekit.yaml:ro

  # Optional parts, switched on with a profile.
  rembg:
    profiles: [rembg]
    build: ./rembg

  rspamd:
    profiles: [spam]
    image: rspamd/rspamd:4.2.3
    depends_on: [rspamd-redis]

  rspamd-redis:
    profiles: [spam]
    image: redis:8.8.4-alpine

  caddy:
    image: caddy:2.10-alpine
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - caddy-data:/data
    depends_on: [web, api]

volumes:
  postgres-data:
  valkey-data:
  minio-data:
  mail-data:
  caddy-data:
`;

const env = `# eigen Office: copy to .env and fill in.

# Where people open it
PUBLIC_URL=https://office.example.com
TZ=Europe/Berlin
DEFAULT_LOCALE=de
ORG_NAME="Example GmbH"
LOG_LEVEL=info
MAX_UPLOAD_MB=200
FEATURE_CALLS=true

# Ports
PORT=3000
API_PORT=8080
COLLAB_PORT=4000

# Database
POSTGRES_PASSWORD=
DATABASE_URL=postgres://office:change-me@postgres:5432/office

# Cache
REDIS_URL=redis://valkey:6379

# Files
S3_ENDPOINT=http://minio:9000
S3_BUCKET=office
MINIO_ROOT_USER=office
MINIO_ROOT_PASSWORD=

# Mail
SMTP_HOST=mail
SMTP_PORT=587
IMAP_HOST=mail
MAIL_FROM=office@example.com
STALWART_URL=http://mail:8080
STALWART_ADMIN_PASSWORD=
MAIL_RELAY_PASSWORD=

# Calls
LIVEKIT_URL=wss://office.example.com/rtc
LIVEKIT_API_KEY=
LIVEKIT_API_SECRET=

# Sign-in
OIDC_ISSUER=https://id.example.com/realms/example
OIDC_CLIENT_ID=office
OIDC_CLIENT_SECRET=

# Secrets the app makes its own sessions with
SESSION_SECRET=
COLLAB_SECRET=
JWT_SIGNING_KEY=

# Outside services (optional)
DEEPL_API_KEY=
MAPS_API_KEY=
`;

const webDockerfile = `# syntax=docker/dockerfile:1.7
FROM node:24-alpine AS build
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/
RUN pnpm install --frozen-lockfile --filter web...
COPY apps/web apps/web
RUN pnpm --filter web build

FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production PORT=3000
COPY --from=build /src/apps/web/build ./build
COPY --from=build /src/apps/web/package.json ./
EXPOSE 3000
USER node
CMD ["node", "build"]
`;

const apiDockerfile = `FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY migrations /migrations
EXPOSE 8080
ENTRYPOINT ["/api"]
`;

const collabDockerfile = `FROM oven/bun:1.3-alpine
WORKDIR /app
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile --production
COPY src src
EXPOSE 4000
CMD ["bun", "src/server.ts"]
`;

const caddyfile = `{$PUBLIC_HOST} {
	encode zstd gzip

	handle_path /api/* {
		reverse_proxy api:8080
	}
	handle /collab/* {
		reverse_proxy collab:4000
	}
	handle /rtc/* {
		reverse_proxy livekit:7880
	}
	handle {
		reverse_proxy web:3000
	}
}
`;

const livekit = `port: 7880
rtc:
  tcp_port: 7881
  udp_port: 7882
  use_external_ip: true
keys:
  # set from LIVEKIT_API_KEY and LIVEKIT_API_SECRET
  office: \${LIVEKIT_API_SECRET}
room:
  empty_timeout: 300
  max_participants: 50
logging:
  level: info
`;

const stalwart = `[server]
hostname = "mail.example.com"

[server.listener.smtp]
bind = ["[::]:25"]
protocol = "smtp"

[server.listener.submission]
bind = ["[::]:587"]
protocol = "smtp"

[server.listener.imaps]
bind = ["[::]:993"]
protocol = "imap"
tls.implicit = true

[storage]
data = "rocksdb"
blob = "rocksdb"
directory = "internal"

[directory.internal]
type = "internal"
store = "rocksdb"

[authentication.fallback-admin]
user = "admin"
secret = "%{env:STALWART_ADMIN_PASSWORD}%"
`;

const files: Record<string, string> = {
  "compose.yaml": compose,
  ".env.example": env,
  "apps/web/Dockerfile": webDockerfile,
  "apps/api/Dockerfile": apiDockerfile,
  "apps/collab/Dockerfile": collabDockerfile,
  "rembg/Dockerfile": `FROM python:3.13-slim\nRUN pip install --no-cache-dir "rembg[cpu,cli]==2.0.67"\nEXPOSE 7000\nCMD ["rembg", "s", "--host", "0.0.0.0", "--port", "7000"]\n`,
  Caddyfile: caddyfile,
  "deploy/livekit.yaml": livekit,
  "deploy/stalwart/config.toml": stalwart,
  "README.md": `# eigen Office

Mail, calendar, documents, chat and calls for a small company, in one place.

## Run it

\`\`\`sh
cp .env.example .env   # fill in the empty values
docker compose up -d
\`\`\`

Then open the address in \`PUBLIC_URL\`. The first person to sign in becomes its admin.

## What runs

| Service  | What it does                         |
|----------|--------------------------------------|
| web      | The app people open (SvelteKit)      |
| api      | Accounts, files, mail and calendar (Go) |
| collab   | Live editing of documents (Bun)      |
| postgres | The data                             |
| valkey   | Sessions and queues                  |
| minio    | Files                                |
| mail     | Stalwart mail server                 |
| livekit  | Audio and video calls                |
| caddy    | HTTPS in front of it all             |

See [docs/self-hosting.md](docs/self-hosting.md) for ports and backups.
`,
  "AGENTS.md": `# Notes for coding agents

- The api creates the company's mailboxes through Stalwart's management API at
  startup (internal/mail/stalwart.go). It needs STALWART_ADMIN_PASSWORD.
- Calls need UDP 7882 open to the internet; TCP 7881 is the fallback.
- Run \`make check\` before a commit.
`,
  Makefile: `.PHONY: dev check build

dev:
\tdocker compose up --build

check:
\tpnpm -r lint && pnpm -r test
\tcd apps/api && go vet ./... && go test ./...

build:
\tdocker compose build
`,
  "package.json": `{
  "name": "eigen-office",
  "private": true,
  "packageManager": "pnpm@10.18.0",
  "scripts": {
    "dev": "pnpm -r --parallel dev",
    "lint": "pnpm -r lint",
    "test": "pnpm -r test"
  }
}
`,
  "pnpm-workspace.yaml": `packages:
  - apps/web
  - apps/collab
`,
  "apps/web/package.json": `{
  "name": "web",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite dev",
    "build": "vite build",
    "lint": "svelte-check"
  },
  "dependencies": {
    "@sveltejs/kit": "2.48.0",
    "svelte": "5.59.1",
    "yjs": "13.6.27"
  },
  "devDependencies": {
    "@sveltejs/adapter-node": "5.4.0",
    "typescript": "5.9.3",
    "vite": "8.3.8"
  }
}
`,
  "apps/web/svelte.config.js": `import adapter from "@sveltejs/adapter-node";

export default {
  kit: { adapter: adapter() },
};
`,
  "apps/web/vite.config.ts": `import { sveltekit } from "@sveltejs/kit/vite";
import { defineConfig } from "vite";

export default defineConfig({ plugins: [sveltekit()] });
`,
  "apps/web/tsconfig.json": `{
  "extends": "./.svelte-kit/tsconfig.json",
  "compilerOptions": { "strict": true }
}
`,
  "apps/web/src/routes/+page.svelte": `<script lang="ts">
  let { data } = $props();
</script>

<h1>Good morning, {data.user.name}</h1>
<p>{data.unread} new messages, {data.meetings} meetings today.</p>
`,
  "apps/web/src/lib/api.ts": `const base = import.meta.env.API_URL ?? "/api";

export async function get<T>(path: string): Promise<T> {
  const r = await fetch(base + path, { credentials: "include" });
  if (!r.ok) throw new Error(\`\${path}: HTTP \${r.status}\`);
  return r.json();
}
`,
  "apps/api/go.mod": `module github.com/eigen-hq/office/api

go 1.25

require (
	github.com/jackc/pgx/v5 v5.7.6
	github.com/livekit/server-sdk-go/v2 v2.11.3
	github.com/redis/go-redis/v9 v9.14.0
)
`,
  "apps/api/cmd/server/main.go": `package main

import (
	"log"
	"net/http"
	"os"

	"github.com/eigen-hq/office/api/internal/mail"
	"github.com/eigen-hq/office/api/internal/store"
)

func main() {
	db, err := store.Open(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The company's mailboxes come from Stalwart's management API.
	if err := mail.Provision(os.Getenv("STALWART_URL"), os.Getenv("STALWART_ADMIN_PASSWORD"), db); err != nil {
		log.Fatalf("mail server: %v", err)
	}
	log.Fatal(http.ListenAndServe(":"+env("API_PORT", "8080"), routes(db)))
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
`,
  "apps/api/internal/mail/stalwart.go": `package mail

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// Provision creates the company's mail account in Stalwart, once.
func Provision(url, admin string, db Accounts) error {
	body, _ := json.Marshal(map[string]any{
		"type":   "individual",
		"name":   "office",
		"emails": []string{db.Sender()},
	})
	req, _ := http.NewRequest(http.MethodPost, url+"/api/principal", bytes.NewReader(body))
	req.SetBasicAuth("admin", admin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("account %s: HTTP %d", "office", resp.StatusCode)
	}
	return nil
}
`,
  "apps/api/migrations/0001_init.sql": `create table accounts (
  id uuid primary key default gen_random_uuid(),
  email text not null unique,
  name text not null,
  created_at timestamptz not null default now()
);

create table files (
  id uuid primary key default gen_random_uuid(),
  owner uuid not null references accounts(id),
  path text not null,
  size bigint not null
);
`,
  "apps/collab/package.json": `{
  "name": "collab",
  "private": true,
  "type": "module",
  "dependencies": {
    "hocuspocus": "3.2.0",
    "yjs": "13.6.27"
  }
}
`,
  "apps/collab/src/server.ts": `import { Server } from "@hocuspocus/server";

const server = new Server({
  port: Number(process.env.COLLAB_PORT ?? 4000),
  async onAuthenticate({ token }) {
    if (token !== process.env.COLLAB_SECRET) throw new Error("not allowed");
  },
});

server.listen();
`,
  "deploy/postgres/init.sql": `create extension if not exists pgcrypto;
`,
  "scripts/wait-for.sh": `#!/bin/sh
# Waits until a TCP port answers: wait-for.sh host port
set -eu
until nc -z "$1" "$2"; do
  echo "waiting for $1:$2"
  sleep 1
done
`,
  ".github/workflows/ci.yml": `name: ci
on: [push, pull_request]
jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v5
      - uses: pnpm/action-setup@v4
      - run: make check
`,
  ".gitignore": `node_modules
.env
build
.svelte-kit
`,
  ".dockerignore": `node_modules
.git
.env
`,
  "docs/self-hosting.md": `# Self-hosting

Open these ports: 80 and 443 (web), 25, 587 and 993 (mail), 7881/tcp and
7882/udp (calls). Back up the volumes postgres-data, minio-data and mail-data.
`,
};

const more = [
  "LICENSE",
  "pnpm-lock.yaml",
  "docs/architecture.md",
  "apps/web/src/app.html",
  "apps/web/src/routes/+layout.svelte",
  "apps/web/src/routes/mail/+page.svelte",
  "apps/web/src/routes/calendar/+page.svelte",
  "apps/web/src/routes/docs/+page.svelte",
  "apps/web/src/lib/components/Composer.svelte",
  "apps/web/static/favicon.svg",
  "apps/web/static/logo.png",
  "apps/api/go.sum",
  "apps/api/cmd/server/routes.go",
  "apps/api/internal/calls/livekit.go",
  "apps/api/internal/store/postgres.go",
  "apps/api/internal/store/postgres_test.go",
  "apps/api/migrations/0002_calendar.sql",
  "apps/collab/bun.lock",
  "apps/collab/tsconfig.json",
  "scripts/seed.sh",
  ".github/workflows/release.yml",
];

/** The repository's files as the tree endpoint lists them. */
export function officeTree(): S["DeployTree"] {
  const out = new Map<string, S["DeployTree"]["files"][number]>();
  for (const p of [...Object.keys(files), ...more]) {
    const parts = p.split("/");
    for (let i = 1; i < parts.length; i++) out.set(parts.slice(0, i).join("/"), { path: parts.slice(0, i).join("/"), kind: "folder" });
    out.set(p, { path: p, kind: "file", size: files[p]?.length ?? 1200 + p.length * 37 });
  }
  return { files: [...out.values()].sort((a, b) => a.path.localeCompare(b.path)) };
}

/** One file or folder of the repository, as listDeployFiles answers. */
export function officeFile(path: string): S["DeployFiles"] | undefined {
  const tree = officeTree().files;
  const entry = tree.find((f) => f.path === path);
  if (!entry && path) return undefined;
  if (!entry || entry.kind === "folder") {
    const pre = path ? `${path}/` : "";
    return {
      path,
      files: tree.filter((f) => f.path.startsWith(pre) && !f.path.slice(pre.length).includes("/")).map((f) => ({ name: f.path.slice(pre.length), kind: f.kind, ...(f.size ? { size: f.size } : {}) })),
    };
  }
  if (/\.(png|jpg|ico)$/.test(path)) return { path, binary: true };
  if (path === ".env.example") {
    // As the API: an env file goes with its names only.
    return { path, text: env.replace(/^([A-Z_]+)=.*$/gm, "$1="), withheld: "Only the names: the values of an env file do not go to the model." };
  }
  return { path, text: files[path] ?? `# ${path}\n` };
}

type Var = NonNullable<S["DeployScan"]["variables"]>[number];
const v = (name: string, cls: Var["class"], from: string[], more: Partial<Var> = {}): Var => ({ name, class: cls, from, ...more });

/** What the rules read in the repository (E-316). */
export const officeScan: S["DeployScan"] = {
  files: [
    { path: ".env.example", kind: "env" },
    { path: "AGENTS.md", kind: "docs" },
    { path: "Caddyfile", kind: "proxy" },
    { path: "Makefile", kind: "build" },
    { path: "README.md", kind: "docs" },
    { path: "apps/api/Dockerfile", kind: "dockerfile", images: ["golang:1.25-alpine", "gcr.io/distroless/static-debian12:nonroot"] },
    { path: "apps/api/go.mod", kind: "language" },
    { path: "apps/collab/Dockerfile", kind: "dockerfile", images: ["oven/bun:1.3-alpine"] },
    { path: "apps/collab/package.json", kind: "language" },
    { path: "apps/web/Dockerfile", kind: "dockerfile", images: ["node:24-alpine"] },
    { path: "apps/web/package.json", kind: "language" },
    { path: "compose.yaml", kind: "compose" },
    { path: "rembg/Dockerfile", kind: "dockerfile", images: ["python:3.13-slim"] },
    { path: "deploy/livekit.yaml", kind: "config" },
    { path: "deploy/stalwart/config.toml", kind: "config" },
    { path: "docs/self-hosting.md", kind: "docs" },
    { path: "scripts/wait-for.sh", kind: "script" },
  ],
  services: [
    { file: "compose.yaml", name: "web", image: "ghcr.io/eigen-hq/office-web:2.4.0", build: "apps/web", dependsOn: ["api", "collab"] },
    { file: "compose.yaml", name: "api", image: "ghcr.io/eigen-hq/office-api:2.4.0", build: "apps/api", dependsOn: ["postgres", "valkey", "minio", "mail", "livekit"] },
    { file: "compose.yaml", name: "collab", image: "ghcr.io/eigen-hq/office-collab:2.4.0", build: "apps/collab", dependsOn: ["valkey"] },
    { file: "compose.yaml", name: "postgres", image: "postgres:17-alpine", volumes: ["postgres-data:/var/lib/postgresql/data", "./deploy/postgres/init.sql:/docker-entrypoint-initdb.d/init.sql:ro"] },
    { file: "compose.yaml", name: "valkey", image: "valkey/valkey:8-alpine", volumes: ["valkey-data:/data"] },
    { file: "compose.yaml", name: "minio", image: "minio/minio:RELEASE.2025-09-07T16-13-09Z", volumes: ["minio-data:/data"] },
    { file: "compose.yaml", name: "mail", image: "stalwartlabs/stalwart:v0.13", ports: ["25:25", "587:587", "993:993"], volumes: ["mail-data:/opt/stalwart", "./deploy/stalwart/config.toml:/opt/stalwart/etc/config.toml:ro"] },
    { file: "compose.yaml", name: "livekit", image: "livekit/livekit-server:v1.9.1", ports: ["7881:7881", "7882:7882/udp"], volumes: ["./deploy/livekit.yaml:/etc/livekit.yaml:ro"] },
    { file: "compose.yaml", name: "rembg", build: "rembg", profiles: ["rembg"] },
    { file: "compose.yaml", name: "rspamd", image: "rspamd/rspamd:4.2.3", dependsOn: ["rspamd-redis"], profiles: ["spam"] },
    { file: "compose.yaml", name: "rspamd-redis", image: "redis:8.8.4-alpine", profiles: ["spam"] },
    { file: "compose.yaml", name: "caddy", image: "caddy:2.10-alpine", ports: ["80:80", "443:443"], volumes: ["./Caddyfile:/etc/caddy/Caddyfile:ro", "caddy-data:/data"], dependsOn: ["web", "api"] },
  ],
  variables: [
    v("MAIL_RELAY_PASSWORD", "credential", [".env.example"], { required: true }),
    v("DEEPL_API_KEY", "credential", [".env.example"]),
    v("MAPS_API_KEY", "credential", [".env.example"]),
    v("SESSION_SECRET", "secret", [".env.example", "compose.yaml"], { required: true }),
    v("COLLAB_SECRET", "secret", [".env.example", "compose.yaml", "apps/collab/src/server.ts"], { required: true }),
    v("JWT_SIGNING_KEY", "secret", [".env.example"]),
    v("LIVEKIT_API_KEY", "secret", [".env.example", "compose.yaml"]),
    v("LIVEKIT_API_SECRET", "secret", [".env.example", "compose.yaml", "deploy/livekit.yaml"]),
    v("STALWART_ADMIN_PASSWORD", "secret", [".env.example", "compose.yaml", "deploy/stalwart/config.toml"], { required: true }),
    v("MINIO_ROOT_PASSWORD", "secret", [".env.example", "compose.yaml"]),
    v("DATABASE_URL", "database", [".env.example", "compose.yaml"], { required: true }),
    v("POSTGRES_PASSWORD", "database", [".env.example", "compose.yaml"], { required: true }),
    v("REDIS_URL", "cache", [".env.example", "compose.yaml"], { example: "redis://valkey:6379" }),
    v("S3_ENDPOINT", "bucket", [".env.example", "compose.yaml"], { example: "http://minio:9000" }),
    v("S3_BUCKET", "bucket", [".env.example", "compose.yaml"], { example: "office" }),
    v("MINIO_ROOT_USER", "bucket", [".env.example", "compose.yaml"], { example: "office" }),
    v("OIDC_ISSUER", "login", [".env.example", "compose.yaml"], { example: "https://id.example.com/realms/example" }),
    v("OIDC_CLIENT_ID", "login", [".env.example", "compose.yaml"], { example: "office" }),
    v("OIDC_CLIENT_SECRET", "login", [".env.example", "compose.yaml"]),
    v("SMTP_HOST", "mail", [".env.example", "compose.yaml"], { example: "mail" }),
    v("SMTP_PORT", "mail", [".env.example"], { example: "587" }),
    v("IMAP_HOST", "mail", [".env.example", "compose.yaml"], { example: "mail" }),
    v("MAIL_FROM", "mail", [".env.example"], { example: "office@example.com" }),
    v("STALWART_URL", "mail", [".env.example", "compose.yaml", "apps/api/cmd/server/main.go"], { example: "http://mail:8080" }),
    v("PUBLIC_URL", "url", [".env.example", "compose.yaml"], { example: "https://office.example.com", required: true }),
    v("LIVEKIT_URL", "url", [".env.example", "compose.yaml"], { example: "wss://office.example.com/rtc" }),
    v("API_URL", "url", ["compose.yaml", "apps/web/src/lib/api.ts"], { example: "http://api:8080" }),
    v("COLLAB_URL", "url", ["compose.yaml"], { example: "ws://collab:4000" }),
    v("PORT", "port", [".env.example"], { example: "3000" }),
    v("API_PORT", "port", [".env.example", "apps/api/cmd/server/main.go"], { example: "8080" }),
    v("COLLAB_PORT", "port", [".env.example", "apps/collab/src/server.ts"], { example: "4000" }),
    v("TZ", "setting", [".env.example"], { example: "Europe/Berlin" }),
    v("DEFAULT_LOCALE", "setting", [".env.example"], { example: "de" }),
    v("ORG_NAME", "setting", [".env.example"], { example: "Example GmbH" }),
    v("LOG_LEVEL", "setting", [".env.example"], { example: "info" }),
    v("MAX_UPLOAD_MB", "setting", [".env.example"], { example: "200" }),
    v("FEATURE_CALLS", "setting", [".env.example"], { example: "true" }),
  ],
  needs: ["postgres", "redis", "s3", "mail", "oidc"],
};

/** What the platform proposes for it (E-255). */
export const officeFound: S["DeploySetup"] = {
  database: { use: true, engine: "postgres" },
  cache: { use: true },
  bucket: { use: true },
  turn: { use: true },
  models: { use: false },
  login: "oidc",
  ports: [
    { port: 25, protocol: "TCP", description: "Mail from other servers" },
    { port: 587, protocol: "TCP", description: "Mail from people's mail apps" },
    { port: 993, protocol: "TCP", description: "Mailboxes over IMAP" },
  ],
  hosts: [{ subdomain: "mail", kind: "tcp", port: 993 }],
  storage: [
    { path: "/opt/stalwart", size: "10Gi" },
    { path: "/data", size: "1Gi" },
  ],
  settings: [
    { name: "TZ", value: "Europe/Berlin" },
    { name: "DEFAULT_LOCALE", value: "de" },
    { name: "ORG_NAME", value: "Example GmbH" },
    { name: "LOG_LEVEL", value: "info" },
    { name: "MAX_UPLOAD_MB", value: "200" },
    { name: "FEATURE_CALLS", value: "true" },
  ],
  secrets: [
    { name: "MAIL_RELAY_PASSWORD", description: "Password of the mail relay the office sends outside mail through." },
    { name: "DEEPL_API_KEY", description: "Key of DeepL, for translations; leave empty without it." },
  ],
};

/**
 * What the app the packer made runs of the services (E-414), as the API's
 * rule finds it for this scan and a manifest of web's published image with
 * api, collab and the mail server as containers, and the cell's database,
 * cache, bucket and TURN (internal/api TestAppServices checks the same).
 */
export const officeServices: NonNullable<S["Deploy"]["services"]> = [
  { name: "web", image: "ghcr.io/eigen-hq/office-web:2.4.0", build: "apps/web", runs: "app" },
  { name: "api", image: "ghcr.io/eigen-hq/office-api:2.4.0", build: "apps/api", runs: "app" },
  { name: "collab", image: "ghcr.io/eigen-hq/office-collab:2.4.0", build: "apps/collab", runs: "app" },
  { name: "postgres", image: "postgres:17-alpine", runs: "cell", by: "database" },
  { name: "valkey", image: "valkey/valkey:8-alpine", runs: "cell", by: "cache" },
  { name: "minio", image: "minio/minio:RELEASE.2025-09-07T16-13-09Z", runs: "cell", by: "bucket" },
  { name: "mail", image: "stalwartlabs/stalwart:v0.13", runs: "app" },
  {
    name: "livekit",
    image: "livekit/livekit-server:v1.9.1",
    runs: "out",
    loses: "Calls run straight between the browsers instead, which holds up for a few people at a time.",
    blocked: "The cell cannot run a call server of an app's own yet.",
  },
  { name: "rembg", build: "rembg", runs: "out", loses: "Pictures cannot have their background removed.", profiles: ["rembg"] },
  { name: "rspamd", image: "rspamd/rspamd:4.2.3", runs: "out", loses: "Incoming mail is not checked for spam.", profiles: ["spam"] },
  { name: "rspamd-redis", image: "redis:8.8.4-alpine", runs: "out", of: "rspamd", profiles: ["spam"] },
  { name: "caddy", image: "caddy:2.10-alpine", runs: "cell", by: "entrance" },
];
