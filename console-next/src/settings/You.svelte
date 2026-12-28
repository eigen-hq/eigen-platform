<script lang="ts">
  // One's profile, as Eigen Office's: a picture over it, who one is, then how one is
  // reached, how one signs in and how the agents speak to one, each value set where
  // it stands.
  import CopyIcon from "phosphor-svelte/lib/DownloadSimpleIcon";
  import PhoneIcon from "phosphor-svelte/lib/DeviceMobileIcon";
  import PasswordIcon from "phosphor-svelte/lib/PasswordIcon";
  import OutIcon from "phosphor-svelte/lib/SignOutIcon";
  import RemoveIcon from "phosphor-svelte/lib/TrashIcon";
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { change, LoginError, type Change } from "$lib/api/auth";
  import { carry, make, Refused, save, send } from "$lib/api/write";
  import { LANG, LANGUAGES, speak } from "$lib/language";
  import { admin } from "$lib/rights";
  import { personName } from "$lib/say";
  import { beside, when } from "$lib/words";
  import Face from "../parts/Face.svelte";
  import Flip from "../parts/Flip.svelte";
  import Go from "../parts/Go.svelte";
  import Part from "../parts/Part.svelte";
  import Pick from "../parts/Pick.svelte";
  import There from "../parts/There.svelte";
  import Tool from "../parts/Tool.svelte";
  import Word from "../parts/Word.svelte";
  import { ask } from "../shell/asked.svelte";
  import CoverMenu from "../shell/CoverMenu.svelte";
  import { coverOf, coverUrls } from "../shell/covers.svelte";
  import Picture from "../shell/Picture.svelte";
  import Does from "./Does.svelte";
  import Elsewhere from "./Elsewhere.svelte";
  import Own from "./Own.svelte";

  type S = components["schemas"];
  const me = read("/v0/whoami"), users = read("/v0/users"), company = read("/v0/company"), signIn = read("/v0/me/sign-in"), sessions = read("/v0/me/sessions"), likes = read("/v0/me/preferences"), mail = read("/v0/me/mail-address");
  const cover = $derived(coverOf("/you"));

  const set = (to: Partial<S["Preferences"]>) => {
    const { length, words, language, quietFrom, quietUntil, emergency, morning } = likes.value!;
    return make(() => send("put", "/v0/me/preferences", { body: { length, words, language, quietFrom, quietUntil, emergency, morning, ...to } }));
  };
  const mailTo = (address: string, code?: string) => make(() => send("put", "/v0/me/mail-address", { body: { address, code } }));

  const hour = (h: number) => `${String(h).padStart(2, "0")}:00`;
  const hours = Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: hour(h) }));
  /** The same hour twice is none. */
  const quiet = (from: string) => {
    const until = likes.value!.quietUntil;
    return set(from === "none" ? { quietFrom: until } : { quietFrom: Number(from), quietUntil: Number(from) === until || likes.value!.quietFrom === until ? (Number(from) === 8 ? 9 : 8) : until });
  };
  /** It is chosen at the sign-in, which comes back to here. */
  const choose = (what: Change) => () =>
    make(() =>
      change(what).catch((e: unknown) => {
        throw e instanceof LoginError ? new Refused(e.failure) : e;
      }),
    );
  const takeOut = (p: S["MySignIn"]["phones"][number]) => (at: HTMLElement) =>
    ask(at, { title: `Take ${p.name || "this phone"} out?`, text: "Its codes sign you in no more.", yes: "Take it out", bad: true, does: () => carry(() => send("delete", "/v0/me/sign-in/phones/{id}", { at: { id: p.id } })) });
</script>

<There of={[me, users, company, signIn, sessions, likes, mail]}>
  {#if me.value && signIn.value && likes.value}
    {@const name = personName(users.value, me.value.username)}
    {@const l = likes.value}
    {@const none = l.quietFrom === l.quietUntil}
    <div class="px-1">
      <div class="relative isolate h-26 rounded-lg">
        <div class="absolute inset-0 -z-10 overflow-hidden rounded-lg" aria-hidden="true"><Picture urls={coverUrls(cover)} ink={"ink" in cover ? cover.ink : undefined} /></div>
        <CoverMenu place="/you" over />
      </div>
    </div>
    <div class="flex gap-4 px-1">
      <Face {name} own large />
      <div class="flex min-w-0 flex-1 flex-col justify-center gap-1">
        <p class="flex h-8 items-center text-xl font-semibold pointer-coarse:h-9"><span class="truncate">{name}</span></p>
        <p class="flex h-8 items-center text-muted-foreground pointer-coarse:h-9"><span class="truncate">{mail.value?.address || signIn.value.email || signIn.value.username}</span></p>
      </div>
    </div>
    <Part title="Your account">
      <Own label="Company" text={company.value?.name} />
      <Own label="May do" text={admin(me.value) ? "Change everything here" : "See everything here"} />
      {#if mail.value}
        <Own label="Mail goes to"><Word label="Mail goes to" value={mail.value.address} placeholder={mail.value.mailbox ?? "Add an address"} most={254} onkeep={(to) => mailTo(to)} /></Own>
        {#if mail.value.waiting}
          {@const to = mail.value.waiting.address}
          <Own long label="Code from the mail to {to}"><Word label="Code from the mail" value="" placeholder="Six digits" most={6} onkeep={(code) => mailTo(to, code)} /></Own>
        {:else if mail.value.before}
          {@const before = mail.value.before}
          <Own long label="Until now it went to {before}"><Go variant="ghost" does={() => mailTo(before)}>Take it back</Go></Own>
        {/if}
      {/if}
    </Part>
    <Part title="Sign-in">
      <Own label="Name" text={signIn.value.username} />
      <Does label={signIn.value.passwordSet ? "Change password" : "Set a password"} end={signIn.value.passwordSet && `Set ${when(signIn.value.passwordSet)}`} icon={PasswordIcon} does={choose("password")} />
      {#each signIn.value.phones as p (p.id)}
        <Own label="Phone"><span class="py-1.5">{beside(p.name || "Your phone", signIn.value.phones.length > 1 && when(p.added))}</span>{#if signIn.value.phones.length > 1}<span class="-mr-1 ml-1"><Tool label="Take {p.name || 'this phone'} out" icon={RemoveIcon} does={takeOut(p)} /></span>{/if}</Own>
      {/each}
      <!-- With a new one beside it the old one is taken out first. -->
      {#if signIn.value.phones.length < 2}<Does label={signIn.value.phones.length ? "Connect a new phone" : "Connect a phone"} end={signIn.value.phones.length ? undefined : "None yet"} icon={PhoneIcon} does={choose("phone")} />{/if}
      <Does label="Download a copy of your data" end="ZIP" icon={CopyIcon} does={() => make(() => save("/v0/me/data", "your-data.zip"))} />
    </Part>
    <Part title="How agents work with you">
      <Own label="Language"><Pick label="Language" value={LANG} options={LANGUAGES} onpick={speak} /></Own>
      <Own label="Answers"><Pick label="Answers" value={l.length} options={[{ value: "short", label: "Short" }, { value: "normal", label: "Normal" }, { value: "long", label: "Long" }]} onpick={(length) => set({ length })} /></Own>
      <Own label="Words"><Pick label="Words" value={l.words} options={[{ value: "plain", label: "Plain", hint: "Technical terms are explained." }, { value: "technical", label: "Technical", hint: "With versions, limits and logs." }]} onpick={(words) => set({ words })} /></Own>
      <Own label="Quiet hours">
        <Pick label="Quiet from" value={none ? "none" : String(l.quietFrom)} options={[{ value: "none", label: "None" }, ...hours.filter((h) => none || h.value !== String(l.quietUntil))]} onpick={quiet} />
        {#if !none}<span class="mr-[11px]">to</span><Pick label="Quiet until" value={String(l.quietUntil)} options={hours.filter((h) => h.value !== String(l.quietFrom))} onpick={(h) => set({ quietUntil: Number(h) })} />{/if}
      </Own>
      <Own label="Time zone" text={l.timeZone.replaceAll("_", " ")} />
      <Own label="A word in the morning on what waits"><Flip label="A word in the morning on what waits" on={l.morning === "on"} onflip={(on) => set({ morning: on ? "on" : "off" })} /></Own>
      {#if l.warned}<Own label="In an emergency"><Pick label="In an emergency" value={l.emergency} options={[{ value: "mail", label: "Mail me too", hint: "Also in your quiet hours." }, { value: "channels", label: "Only the company's channels", hint: "Without any, you get a mail still." }]} onpick={(emergency) => set({ emergency })} /></Own>{/if}
    </Part>
    <Part title="Where you are signed in">
      {#each sessions.value ?? [] as s (s.id)}
        {@const where = s.browser && s.system ? `${s.browser} on ${s.system}` : "Another device"}
        <Own label={where}>
          <span class="py-1.5">{s.here ? "Here" : when(s.lastSeen)}</span>
          {#if !s.here}<span class="-mr-1 ml-1"><Tool label="Sign out {where}" icon={OutIcon} does={() => make(() => send("delete", "/v0/me/sessions/{id}", { at: { id: s.id } }))} /></span>{/if}
        </Own>
      {/each}
      <Elsewhere />
    </Part>
  {/if}
</There>
