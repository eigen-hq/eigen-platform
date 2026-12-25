// An export goes straight into the browser's downloads, whatever its size
// (E-850): the API lets this browser fetch it once, and a plain link does
// the rest. What the API refuses is said here, before the browser starts.
import { api, must } from "./api/client.ts";

export async function saveExport(folder: string): Promise<void> {
  must(await api.POST("/v0/exports/{folder}/download", { params: { path: { folder } } }));
  const a = document.createElement("a");
  a.href = `/v0/exports/${encodeURIComponent(folder)}/download`;
  a.download = `${folder}.zip`;
  a.click();
}

/** What a person reads once the browser has it. */
export const SAVING = "Your browser is downloading it. You can go on here meanwhile.";

/** Hands a file that came as an answer to the browser to save; says its name. */
export function saveAnswer(r: Response, blob: Blob, otherwise: string): string {
  const file = /filename="([^"]+)"/.exec(r.headers.get("Content-Disposition") ?? "")?.[1] ?? otherwise;
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = file;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
  return file;
}

/** Everything the platform keeps about someone (E-1261): one's own, or that of somebody who cannot take it any more. */
export async function savePersonData(username?: string): Promise<string> {
  const r = username
    ? await api.POST("/v0/users/{name}/data", { params: { path: { name: username } }, parseAs: "blob" })
    : await api.POST("/v0/me/data", { parseAs: "blob" });
  return saveAnswer(r.response, must(r) as unknown as Blob, "data.zip");
}
