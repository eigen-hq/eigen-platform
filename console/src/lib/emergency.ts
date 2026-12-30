// The emergency sheet (E-905): the one page that brings a lost cell back.
// It is of use only outside the cell, so the person downloads it.
import { api, must } from "./api/client";

/** Makes the sheet, for the day the cell is gone or for a move to a new server (E-1862), and hands it to the browser to save; answers its file name. */
export async function takeSheet(what: "loss" | "move" = "loss"): Promise<string> {
  const r = await api.POST("/v0/emergency-sheet", { params: { query: { for: what } }, parseAs: "blob" });
  const blob = must(r) as unknown as Blob;
  const file = /filename="([^"]+)"/.exec(r.response.headers.get("Content-Disposition") ?? "")?.[1] ?? "emergency-sheet.html";
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = file;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
  return file;
}
