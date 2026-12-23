// An export goes straight into the browser's downloads, whatever its size
// (E-842): the API lets this browser fetch it once, and a plain link does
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
