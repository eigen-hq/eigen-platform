// Files a person sends to an agent with a task or a reply (E-209). Each
// uploads as soon as it is picked; the message then names their IDs.
import { api, must } from "./api/client.ts";
import type { components } from "./api/schema";
import { decimal } from "./text.ts";

type Attachment = components["schemas"]["TaskAttachment"];

/** Files in one message, at most. */
export const MAX_FILES = 4;
/** What an agent reads, for the file picker; the API checks the content. */
export const accept = "image/png,image/jpeg,image/gif,image/webp,application/pdf,text/*,.md,.log,.json,.yaml,.yml,.csv,.toml,.ini,.conf,.zip,.tar.gz,.tgz";

/** Keeps a file for the next message; refused when larger than the API takes. */
export async function upload(f: File): Promise<Attachment> {
  const archive = /\.(zip|tgz|gz)$/i.test(f.name);
  if (f.size > (archive ? 20 : 5) << 20) throw new Error(archive ? "An archive has at most 20 MB. A larger app goes in on Apps, under Add an app." : "A file has at most 5 MB.");
  return must(await api.POST("/v0/attachments", { params: { query: { name: f.name } }, body: f, bodySerializer: (b) => b, headers: { "Content-Type": f.type || "application/octet-stream" } }));
}

/** A task's file as a blob URL, since the API wants the token an img src does not send. Revoke it when done. */
export async function fileURL(task: string, id: string) {
  const r = await api.GET("/v0/tasks/{name}/attachments/{id}", { params: { path: { name: task, id } }, parseAs: "blob" });
  return URL.createObjectURL(must(r));
}

export const fileSize = (b: number) => (b < 1024 ? `${b} B` : b < 1 << 20 ? `${Math.round(b / 1024)} KB` : `${decimal(b / (1 << 20), 1, true)} MB`);
