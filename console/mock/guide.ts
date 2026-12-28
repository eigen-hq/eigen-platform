// The platform's guide for the mock (E-412), read from docs/guide as the
// API reads its embedded copy: the fields between the --- lines, the body
// after them, the domain filled in. Areas as in docs/guide/guide.go.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { components } from "../src/lib/api/schema";

type Guide = components["schemas"]["Guide"];
const dir = fileURLToPath(new URL("../../docs/guide/", import.meta.url));
const lang = process.env.CELL_LANG === "de" ? "de" : "en";
const areas = ["Get started", "How it works", "People and sign-in", "Apps", "Data and backups", "Machines and health", "Mail", "AI models", "Agents and changes", "Reference"];

// ponytail: one key: value per line, as the guide writes them; not YAML.
function read(path: string, domain: string) {
  const text = readFileSync(dir + path, "utf8").replaceAll("{{domain}}", domain);
  const [, front = "", body = ""] = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/.exec(text) ?? [];
  const fields: Record<string, string> = Object.fromEntries(front.split("\n").map((l) => l.split(/:\s(.*)/s).map((v) => v.trim().replace(/^"(.*)"$/, "$1"))));
  return { fields, body: body.trim() };
}

export function guide(domain: string): Guide {
  const sections = readdirSync(dir)
    .filter((f) => f.endsWith(".md") && f !== "README.md")
    .sort()
    .map((f) => {
      const { fields, body } = read(f, domain);
      const said = lang === "en" ? { fields, body } : read(`${lang}/${f}`, domain);
      return { slug: f.replace(/\.md$/, ""), title: said.fields.title ?? f, summary: said.fields.summary ?? "", area: fields.area ?? areas[0]!, order: Number(fields.order ?? 99), icon: fields.icon ?? "draft", ...(fields.page ? { page: fields.page } : {}), ...(fields.picture ? { picture: fields.picture } : {}), body: said.body };
    })
    .sort((a, b) => areas.indexOf(a.area) - areas.indexOf(b.area) || a.order - b.order);
  return { language: lang, areas, sections };
}