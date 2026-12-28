// What is connected from outside: agents of other companies, and systems whose tools
// the agents use. Both are saved whole.
import type { components } from "$lib/api/schema";
import { send } from "$lib/api/write";

type S = components["schemas"];
export type What = "outside" | "tools";
export type Outside = S["RemoteAgent"] & Partial<Pick<S["MCPServer"], "readOnly" | "version" | "lastCall">>;

/** token: none stays as it is, an empty one goes. */
export function save(what: What, o: Omit<Outside, "credential" | "lastCall">, token?: string) {
  const { name, url, description, agents } = o;
  const body = { url, description, agents, ...(token !== undefined && { token }) };
  return what === "outside"
    ? send("put", "/v0/remote-agents/{name}", { at: { name }, body })
    : send("put", "/v0/mcp-servers/{name}", { at: { name }, body: { ...body, readOnly: o.readOnly ?? [], version: o.version ?? "" } });
}
