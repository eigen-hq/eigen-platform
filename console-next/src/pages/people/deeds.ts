// What one does with someone's account, each by the reason one has for it.
import KeyIcon from "phosphor-svelte/lib/KeyIcon";
import DataIcon from "phosphor-svelte/lib/DownloadSimpleIcon";
import LockIcon from "phosphor-svelte/lib/LockIcon";
import UnlockIcon from "phosphor-svelte/lib/LockOpenIcon";
import InviteIcon from "phosphor-svelte/lib/PaperPlaneTiltIcon";
import OutIcon from "phosphor-svelte/lib/SignOutIcon";
import PhoneIcon from "phosphor-svelte/lib/DeviceMobileIcon";
import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
import KnownIcon from "phosphor-svelte/lib/WarningIcon";
import type { components } from "$lib/api/schema";
import { carry, make, save, send } from "$lib/api/write";
import { firstName } from "$lib/people";
import type { User } from "$lib/say";
import type { Deed } from "../../parts/More.svelte";
import { ask } from "../../shell/asked.svelte";
import { once } from "../../shell/once.svelte";
import { closed, go, router } from "../../shell/router.svelte";
import { tell } from "../../shell/told.svelte";

export const about = (u: { username: string }) => `person/${u.username}`;
/** Leaves what is open once it is gone, unless they are at another one by then. */
const leave = (u: User) => router.open === u.username && go(closed());

/** What was not mailed is handed over. */
export function handOver(u: Pick<User, "username" | "name">, i: components["schemas"]["Invite"]) {
  if (i.mailed || !i.password) return;
  const first = firstName(u);
  once(about(u), {
    title: `Hand this to ${first}`,
    text: `No mail reaches ${first} yet. The password works once, then they choose their own.`,
    lines: [...(i.link ? [{ label: "address to sign in", text: i.link }] : []), { label: "one-time password", text: i.password }],
  });
}
const wayIn = async (u: User) => handOver(u, await send("post", "/v0/users/{name}/invite", { at: { name: u.username } }));
export const invite = (u: User) => make(() => wayIn(u));
/** A program signs in with a password the platform makes. */
export async function programPassword(u: Pick<User, "username" | "name">) {
  const { token } = await send("post", "/v0/users/{name}/tokens", { at: { name: u.username } });
  once(about(u), { title: `The password of ${u.name}`, text: "Enter it in the program. It is shown only now.", lines: [{ label: "name to sign in with", text: u.username }, { label: "password", text: token }] });
}

export function deeds(u: User, hasMailbox: boolean): Deed[] {
  const at = { name: u.username }, first = firstName(u);
  if (u.machine)
    return [
      { label: "New password", icon: KeyIcon, does: (el) => ask(el, { title: `New password for ${u.name}?`, text: "The one it has now stops working at once.", yes: "Make a new one", does: () => carry(() => programPassword(u)) }) },
      { label: "Remove it", icon: DeleteIcon, bad: true, does: (el) => ask(el, { title: `Remove ${u.name}?`, text: "The program gets in nowhere from now on. That cannot be undone.", yes: "Remove", bad: true, does: async () => (await carry(() => send("delete", "/v0/users/{name}", { at })), leave(u)) }) },
    ];
  const data: Deed = { label: "Save their data", icon: DataIcon, does: () => make(() => save(`/v0/users/${encodeURIComponent(u.username)}/data`, `${u.username}.zip`)) };
  if (u.deleteAt)
    return [
      { label: "Bring them back", icon: UnlockIcon, does: () => make(() => send("post", "/v0/users/{name}/unlock", { at })) },
      data,
      { label: "Delete for good now", icon: DeleteIcon, bad: true, does: (el) => ask(el, { title: `Delete ${u.name} for good?`, text: `They cannot be brought back after that.${hasMailbox && !u.mailboxGoes ? " Their mailbox stays, under Domains and addresses." : ""}`, yes: "Delete for good", bad: true, does: async () => (await carry(() => send("delete", "/v0/users/{name}", { at, query: { now: true } })), leave(u)) }) },
    ];
  if (!u.active) return [{ label: "Unlock", icon: UnlockIcon, does: () => make(() => send("post", "/v0/users/{name}/unlock", { at })) }, data];
  const lock: Deed = { label: "Lock them out", icon: LockIcon, bad: true, does: (el) => ask(el, { title: `Lock ${u.name} out?`, text: "They get in nowhere until you unlock them. Their files and mail stay, their mail passwords end.", yes: "Lock", bad: true, does: () => carry(() => send("post", "/v0/users/{name}/lock", { at })) }) };
  if (!u.lastLogin)
    return [
      { label: u.invite ? "Invite them again" : "Invite them", icon: InviteIcon, does: () => invite(u) },
      { label: "Take the account back", icon: DeleteIcon, bad: true, does: (el) => ask(el, { title: `Take back the account of ${u.name}?`, text: `They were never here. The invitation stops working, and the account goes for good${hasMailbox ? ", with their mailbox" : ""}.`, yes: "Take it back", bad: true, does: async () => (await carry(() => send("delete", "/v0/users/{name}", { at, query: { now: true, ...(hasMailbox && { mailbox: true }) } })), leave(u)) }) },
    ];
  return [
    { label: "They forgot their password", icon: KeyIcon, does: (el) => ask(el, { title: `A new password for ${first}?`, text: "They get a way to choose a new one. The old one works until then.", yes: "Send it", does: () => carry(() => wayIn(u)) }) },
    {
      label: "Someone knows their password",
      icon: KnownIcon,
      does: (el) =>
        ask(el, {
          title: "End their password?",
          text: `It stops working at once, and whoever is signed in as ${first} is out, their mail apps too. They choose a new one.`,
          yes: "End it",
          bad: true,
          does: () => carry(async () => handOver(u, await send("post", "/v0/users/{name}/password", { at }))),
        }),
    },
    {
      label: "Their phone is lost",
      icon: PhoneIcon,
      does: (el) =>
        ask(el, {
          title: `Did ${first} lose their phone?`,
          text: "It lets nobody in any more. Their password ends too, they are signed out everywhere, and they set up both anew.",
          yes: "Block it",
          bad: true,
          does: () =>
            carry(async () => {
              const { removed } = await send("delete", "/v0/users/{name}/authenticators", { at });
              if (removed) await wayIn(u);
              else tell({ title: `${first} has no phone set up here`, text: "They sign in with their password alone, so nothing was changed." });
            }),
        }),
    },
    { label: "Sign them out everywhere", icon: OutIcon, does: (el) => ask(el, { title: `Sign ${first} out everywhere?`, text: "They sign in again where they need to. An app may keep them signed in a little longer.", yes: "Sign out", does: () => carry(() => send("delete", "/v0/users/{name}/sessions", { at })) }) },
    lock,
  ];
}
