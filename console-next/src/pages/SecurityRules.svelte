<script lang="ts">
  // What holds for the whole place: how people sign in, what is kept out, what goes
  // out, and when everything updates. What opens a door is asked first, with what
  // that means.
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { carry, make, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { many } from "$lib/words";
  import Flip from "../parts/Flip.svelte";
  import Halves from "../parts/Halves.svelte";
  import Page from "../parts/Page.svelte";
  import Part from "../parts/Part.svelte";
  import Pick from "../parts/Pick.svelte";
  import Rule from "../parts/Rule.svelte";
  import Word from "../parts/Word.svelte";
  import { ask } from "../shell/asked.svelte";

  type S = components["schemas"];
  const me = read("/v0/whoami"), policy = read("/v0/login-policy"), protection = read("/v0/protection"), updates = read("/v0/update-settings");
  const may = $derived(admin(me.value));

  const signIn = (next: Partial<S["LoginPolicy"]>) => send("put", "/v0/login-policy", { body: { ...policy.value!, ...next } });

  type Limit = "mailHour" | "mailDay" | "bandwidth" | "fanOut" | "aiDay";
  type Guards = { bans: boolean; appSec: boolean; communityBlocklist: boolean; mailHold: boolean; office: string[] } & Record<Limit, number>;
  const g = $derived(protection.value?.settings as Guards | undefined);
  /** What whoever hosts the cell allows at most; 0: no such limit. */
  const most = (l: Limit) => Number(protection.value?.ceilings?.[l] ?? 0);
  const guard = (next: Partial<Guards>) => send("put", "/v0/protection", { body: next });
  const open = (at: HTMLElement, title: string, text: string, next: Partial<Guards>) => ask(at, { title, text, yes: "Turn it off", bad: true, does: () => carry(() => guard(next)) });

  const guards: { key: "bans" | "appSec" | "communityBlocklist" | "mailHold"; title: string; text: string; off: string; risk: string }[] = [
    { key: "bans", title: "Keep attackers out", text: "Who guesses passwords or looks for weak spots is refused for 4 hours.", off: "Let attackers try on?", risk: "They can guess passwords as long as they like. It also stops looking for known attacks." },
    { key: "appSec", title: "Stop known attacks", text: "What uses a known vulnerability is stopped before it reaches an app.", off: "Stop looking for known attacks?", risk: "A known vulnerability in an app then lets them in." },
    { key: "communityBlocklist", title: "Learn from others", text: "Who attacked other servers is refused here too. In return yours are told who attacked here.", off: "", risk: "" },
  ];
  const flip = (k: (typeof guards)[number], on: boolean, at: HTMLElement) => {
    // Known attacks are caught by the same watch that keeps attackers out.
    if (on) {
      if (k.key === "communityBlocklist") return void ask(at, { title: "Share who attacks you?", text: "The addresses that attack you go to CrowdSec, who keep the list for everyone. Nothing about your people or data does.", yes: "Share and learn", does: () => carry(() => guard({ communityBlocklist: true })) });
      return make(() => guard(k.key === "appSec" ? { appSec: true, bans: true } : { [k.key]: true }));
    }
    if (k.key === "communityBlocklist") return make(() => guard({ communityBlocklist: false }));
    open(at, k.off, k.risk, k.key === "bans" ? { bans: false, appSec: false } : { [k.key]: false });
  };

  const amount = (n: number, unit: string) => (n ? `${n.toLocaleString("en", n < 1_000_000 ? {} : { notation: "compact", compactDisplay: "long" })} ${unit}` : "No limit");
  const amounts = (l: Limit, all: number[], unit: string) => [...new Set([...all, g![l]])].filter((n) => !most(l) || (n && n <= most(l)) || n === g![l]).sort((a, b) => (a || Infinity) - (b || Infinity)).map((n) => ({ value: String(n), label: amount(n, unit) }));
  const limits: { key: Limit; title: string; text: string; unit: string; all: number[]; risk: string }[] = [
    { key: "mailHour", title: "Mail one person sends", text: "The rest waits and goes out later.", unit: "an hour", all: [50, 100, 200, 500, 0], risk: "A stolen mailbox can then send spam without end." },
    { key: "mailDay", title: "Mail one person sends in a day", text: "", unit: "a day", all: [250, 500, 1000, 2500, 0], risk: "A stolen mailbox can then send spam without end." },
    { key: "bandwidth", title: "What one app sends out", text: "So nobody can use it to flood others. Running apps take it in the next night for updates.", unit: "Mbit/s", all: [10, 25, 50, 100, 250, 0], risk: "Somebody who gets into an app can then flood others with it." },
    { key: "fanOut", title: "Servers one app talks to", text: "One that reaches for more is cut off at once.", unit: "a minute", all: [250, 500, 1000, 2500, 0], risk: "Somebody who gets into an app can then look for victims from here." },
    { key: "aiDay", title: "AI one app uses", text: "Past it, its AI stops for the day, so nothing runs up your bill.", unit: "tokens a day", all: [1_000_000, 5_000_000, 10_000_000, 50_000_000, 0], risk: "A program that runs wild can then use up your budget." },
  ];
  const limit = (l: (typeof limits)[number], n: number, at: HTMLElement) => (n ? make(() => guard({ [l.key]: n })) : open(at, `${l.title}: no limit any more?`, l.risk, { [l.key]: 0 }));

  const window = (body: S["UpdateSettingsRequest"]) => make(() => send("put", "/v0/update-settings", { body }));
  const hour = (h: number) => `${String(h % 24).padStart(2, "0")}:00`;
  const here = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const zone = (z: string) => z.replaceAll("_", " ");
</script>

<Page of={[me, policy, protection, updates]}>
  <Halves>
    {#if policy.value}
      {@const p = policy.value}
      <Part title="How people sign in">
        <Rule title="With the phone too, for everyone" text="Who has none set up does so at the next sign-in.">
          <Flip label="With the phone too, for everyone" on={p.secondFactorRequired} off={!may} onflip={(on, at) => (on ? make(() => signIn({ secondFactorRequired: true })) : void ask(at, { title: "Let people in with a password alone?", text: "Who gets hold of a password then gets into everything that person may open.", yes: "Turn it off", bad: true, does: () => carry(() => signIn({ secondFactorRequired: false })) }))} />
        </Rule>
        <Rule title="A new password has at least" text="The ones people have stay as they are.">
          <Pick label="A new password has at least" off={!may} value={String(p.passwordMinLength)} options={[...new Set([8, 10, 12, 14, 16, 20, p.passwordMinLength])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: many(n, "character") }))} onpick={(n) => make(() => signIn({ passwordMinLength: Number(n) }))} />
        </Rule>
      </Part>
    {/if}
    {#if g}
      <Part title="What is kept out">
        {#each guards as k (k.key)}
          <Rule title={k.title} text={k.text}><Flip label={k.title} off={!may} on={k.key === "appSec" ? g.bans && g.appSec : g[k.key]} onflip={(on, at) => flip(k, on, at)} /></Rule>
        {/each}
        <Rule long title="Never refuse the office" text="Its address on the internet, such as 203.0.113.7. Several with a comma between.">
          {#if may}<Word label="Never refuse the office" value={g.office.join(", ")} placeholder="No address yet" most={400} onkeep={(v) => make(() => guard({ office: v.split(/[\s,]+/).filter(Boolean) }))} />{:else}<p class="py-1.5">{g.office.join(", ") || "None"}</p>{/if}
        </Rule>
      </Part>
    {/if}
    {#snippet more()}
      {#if g}
        <Part title="What goes out">
          <Rule title="Hold who sends spam" text="A mailbox that suddenly sends far more than usual waits for you.">
            <Flip label="Hold who sends spam" off={!may} on={g.mailHold} onflip={(on, at) => (on ? make(() => guard({ mailHold: true })) : open(at, "Let a mailbox send on?", "Spam from a stolen mailbox goes on until somebody notices.", { mailHold: false }))} />
          </Rule>
          {#each limits as l (l.key)}
            <Rule title={l.title} text={l.text}><Pick label={l.title} off={!may} value={String(g[l.key])} options={amounts(l.key, l.all, l.unit)} onpick={(n, at) => limit(l, Number(n), at)} /></Rule>
          {/each}
        </Part>
      {/if}
      {#if updates.value}
        {@const u = updates.value}
        <Part title="When everything updates">
          <Rule title="Begins at" text="Each app is backed up first, and goes back by itself if it does not work.">
            <Pick label="Begins at" off={!may} value={String(u.start)} options={Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: hour(h) }))} onpick={(h) => window({ start: Number(h) })} />
          </Rule>
          <Rule title="Is over by">
            <Pick label="Is over by" off={!may} value={String(u.hours)} options={[...new Set([1, 2, 3, 4, 6, 8, u.hours])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: hour(u.start + n), hint: many(n, "hour") }))} onpick={(n) => window({ hours: Number(n) })} />
          </Rule>
          <Rule title="By the clock of">
            <Pick label="By the clock of" off={!may} value={u.timeZone} options={[...new Set([u.timeZone, here, "UTC"])].map((z) => ({ value: z, label: z ? zone(z) : "UTC, none was set", hint: z === here ? "Where you are now" : undefined }))} onpick={(timeZone) => window({ timeZone })} />
          </Rule>
          <Rule title="Own apps, when their code changes" text="Otherwise each new version of them waits for a yes.">
            <Flip label="Own apps, when their code changes" off={!may} on={u.sourceUpdates === "apply"} onflip={(on) => window({ sourceUpdates: on ? "apply" : "wait" })} />
          </Rule>
        </Part>
      {/if}
    {/snippet}
  </Halves>
</Page>
