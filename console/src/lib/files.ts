// A source's files as an editor shows them: the API's flat list of paths
// as a tree (folders first), the grammar a file is highlighted with, and
// sizes in a person's units.
import type { components } from "./api/schema";
import { decimal } from "./text.ts";

export type Entry = components["schemas"]["DeployTree"]["files"][number];
export type Node = { name: string; path: string; kind: Entry["kind"]; size?: number; children: Node[] };

/** The tree of a list of paths: folders first, then files, each by name. */
export function treeOf(entries: Entry[]): Node {
  const root: Node = { name: "", path: "", kind: "folder", children: [] };
  const folders = new Map<string, Node>([["", root]]);
  const folder = (path: string): Node => {
    let f = folders.get(path);
    if (f) return f;
    const cut = path.lastIndexOf("/");
    f = { name: path.slice(cut + 1), path, kind: "folder", children: [] };
    folder(cut < 0 ? "" : path.slice(0, cut)).children.push(f);
    folders.set(path, f);
    return f;
  };
  for (const e of entries) {
    if (e.kind === "folder") folder(e.path);
    else {
      const cut = e.path.lastIndexOf("/");
      folder(cut < 0 ? "" : e.path.slice(0, cut)).children.push({ name: e.path.slice(cut + 1), path: e.path, kind: e.kind, size: e.size, children: [] });
    }
  }
  const sort = (n: Node) => {
    n.children.sort((a, b) => Number(b.kind === "folder") - Number(a.kind === "folder") || a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
    n.children.forEach(sort);
  };
  sort(root);
  return root;
}

/** The folders on the way to a path: a/b/c gives a and a/b. */
export const parents = (path: string) => path.split("/").slice(0, -1).map((_, i, parts) => parts.slice(0, i + 1).join("/"));

/** The grammar of a file, by its name; "" for plain text. */
export function languageOf(path: string): string {
  const base = path.split("/").pop() ?? "";
  if (/^(Dockerfile|Containerfile)([.-][\w.-]+)?$|\.dockerfile$/i.test(base)) return "dockerfile";
  if (/^(GNU)?[Mm]akefile$|\.mk$/.test(base)) return "makefile";
  if (/^\.env(\..*)?$|\.env$|^\.(npmrc|editorconfig|gitconfig)$/.test(base)) return "ini";
  if (/^\.(git|docker)ignore$|^\.gitattributes$/.test(base)) return "bash";
  if (/^nginx.*\.conf$/.test(base)) return "nginx";
  if (/^(Gemfile|Rakefile)$/.test(base)) return "ruby";
  const ext = base.includes(".") ? base.split(".").pop()!.toLowerCase() : "";
  const byExt: Record<string, string> = {
    yml: "yaml", yaml: "yaml", json: "json", jsonc: "json", lock: "", toml: "ini", ini: "ini", conf: "ini", cfg: "ini", properties: "properties",
    sh: "bash", bash: "bash", zsh: "bash", go: "go", mod: "go", py: "python", rb: "ruby", rs: "rust", php: "php", java: "java", kt: "java",
    js: "javascript", mjs: "javascript", cjs: "javascript", jsx: "javascript", ts: "typescript", tsx: "typescript", mts: "typescript",
    svelte: "xml", vue: "xml", html: "xml", xml: "xml", svg: "xml", css: "css", scss: "css", md: "markdown", mdx: "markdown", sql: "sql", diff: "diff", patch: "diff",
  };
  return byExt[ext] ?? "";
}

/** A size as people read it: 840 B, 12 KB, 3.4 MB. */
export function size(n = 0): string {
  if (n < 1000) return `${n} B`;
  if (n < 1e6) return `${Math.round(n / 1000)} KB`;
  return `${decimal(n / 1e6, n < 1e7 ? 1 : 0, true)} MB`;
}
