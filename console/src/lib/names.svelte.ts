// Every page that reads the people or the groups teaches the console what
// they are called; a page that names one without reading them asks once.
import { SvelteMap } from "svelte/reactivity";
import { api, onNames, signedIn } from "./api/client";
import { tellGroups } from "./groupname.ts";
import { tellPeople } from "./who.ts";

/** What each of a kind is called, by the name the API knows it by; one unknown keeps that. */
function book(ask: () => Promise<unknown>) {
  const names = new SvelteMap<string, string>();
  let asked = false;
  return {
    learn: (key: string, name: string) => void (name && names.get(key) !== name && names.set(key, name)),
    call(key: string) {
      const known = names.get(key);
      // Whoever may not read them keeps what the API said.
      if (known === undefined && !asked && ["admin", "auditor"].includes(signedIn()?.role ?? "")) {
        asked = true;
        setTimeout(() => void ask().catch(() => (asked = false)));
      }
      return known ?? key;
    },
  };
}
const groups = book(() => api.GET("/v0/groups"));
const people = book(() => api.GET("/v0/users"));
onNames((x) => {
  for (const g of x.groups ?? []) groups.learn(g.name, g.title);
  for (const u of x.users ?? []) people.learn(u.username, u.name);
});
tellGroups(groups.call);
tellPeople(people.call);
