// The notes the agents keep (E-105, E-558): forgetting one, bringing it
// back and correcting it, for a person's own notes and the cell's.
import { api, must } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";

export type Note = components["schemas"]["Note"];
const at = (n: Note) => ({ params: { path: { id: n.id } } });

/** Forgets a note; it stays 30 days to be brought back. */
export async function forget(n: Note): Promise<Note> {
  if (n.scope.kind === "person") return must(await api.DELETE("/v0/me/notes/{id}", at(n)));
  must(await api.DELETE("/v0/notes/{id}", at(n))); // answers 204, without the note
  return { ...n, retiredAt: new Date().toISOString() };
}
export const restore = async (n: Note): Promise<Note> => must(n.scope.kind === "person" ? await api.POST("/v0/me/notes/{id}/restore", at(n)) : await api.POST("/v0/notes/{id}/restore", at(n)));
/** The new text as a note that replaces this one; admins only. */
export const correct = async (n: Note, text: string): Promise<Note> => must(await api.PUT("/v0/notes/{id}", { ...at(n), body: { text } }));
export const purge = async (n: Note): Promise<void> => void must(await api.POST("/v0/notes/{id}/purge", at(n)));

/** A list with a note that is new or changed; what it replaced is forgotten. */
export const withNote = (list: Note[], n: Note): Note[] => (list.some((x) => x.id === n.id) ? list.map((x) => (x.id === n.id ? n : x)) : [...list.map((x) => (x.id === n.replaces ? { ...x, retiredAt: n.createdAt } : x)), n]);
/** Without the older texts of notes that were corrected. */
export const current = (list: Note[]): Note[] => {
  const replaced = new Set(list.map((n) => n.replaces));
  return list.filter((n) => !n.retiredAt || !replaced.has(n.id));
};
