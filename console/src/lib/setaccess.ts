// Sets who opens an app. Groups are a change of the app; who comes or goes
// one by one is in, or out, at once and without one (E-1137). Without a
// reason the API says what it was, to everyone in their own language.
import { api, must } from "./api/client";
import type { AccessCall } from "./access";
import type { Change } from "./change";

export async function setAccess(name: string, call: AccessCall, reason?: string): Promise<Change | null> {
  const r = must(await api.PUT("/v0/apps/{name}/access", { params: { path: { name } }, body: { ...call, reason } }));
  // Pages say the names of the people an app opens to: they are learned anew.
  if (call.people) void api.GET("/v0/groups");
  return "approval" in r ? r : null;
}
