<script lang="ts">
  // One change waiting for a yes, as the design draws a decision (E-552):
  // who asks and why, what the app gets, then Yes or No. Its steps and
  // checks stand below on the change's page; here the decider may change
  // the checks (E-313) or the change itself (E-527) before the yes, or let
  // a command run by itself from now on (E-531). Who decides is the API's
  // to say (mayDecide): anyone else reads who asked and why.
  import { Whom, personName } from "../../lib/who";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { argvText, grants, groupsOf, onFail, triedLine, type Change } from "../../lib/change";
  import { ago } from "../../lib/time";
  import { sentence } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { inbox, tomorrow } from "../../shell/inbox.svelte";
  import Checks from "./Checks.svelte";

  let { change: c, title, admin, ondecided }: { change: Change; title: string; admin: boolean; ondecided: () => void } = $props();

  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" });
  const agent = $derived(c.requester.kind === "Agent");
  const who = $derived(Whom(c.requester.name, c.requester.kind));
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).slice(0, 2).join("");

  // What the app gets, what widens its reach first (E-222); an address and its ports one click deeper (E-419).
  const ICON: Record<ReturnType<typeof grants>[number]["icon"], IconName> = { lock: "lock", users: "team", globe: "globe", disk: "files", key: "key", spark: "spark", cpu: "server", building: "home", mic: "mic", mail: "mail", apps: "apps" };
  const gets = $derived([...grants(c).filter((g) => g.warn), ...grants(c).filter((g) => !g.warn)]);
  const groups = $derived(groupsOf(c));
  // What widens its reach always shows; of the rest the first few, then all with a click.
  const few = $derived(Math.max(3, gets.filter((g) => g.warn).length));
  let all = $state(false);
  const tried = $derived(triedLine(c));

  let busy = $state(false);
  let declining = $state(false);
  let failed = $state<unknown>("");
  let last = $state<"approve" | "reject">("approve");
  // Why the person declines, if they say: the agent hears it (E-178).
  let reason = $state("");
  // The checks as the decider edits them; null keeps the proposed ones.
  let draft = $state<components["schemas"]["Check"][] | null>(null);
  let draftOk = $state(true);
  const editable = $derived(c.mayDecide && ["update", "install", "restart"].includes(c.action));
  // The update's patch as the decider edits it; null keeps the proposed
  // one. Its image is fixed again, so the proposal's digests stay out.
  let edit = $state<string | null>(null);
  const patchable = $derived(c.mayDecide && !!c.editable);
  const edited = $derived.by(() => {
    if (edit === null) return undefined;
    try {
      const v = JSON.parse(edit);
      return v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : null;
    } catch {
      return null;
    }
  });
  function startEdit() {
    const { digests: _, ...rest } = (c.patch ?? {}) as Record<string, unknown>;
    edit = JSON.stringify(rest, null, 2);
  }

  // A command it may run by itself from now on: every word stays as it is unless the admin opens it.
  let trust = $state(false);
  let open = $state<number[]>([]);
  const argv = $derived(c.command?.argv ?? []);
  const openable = $derived(c.ruleOffer?.openable ?? []);
  const toggle = (i: number) => (open = open.includes(i) ? open.filter((j) => j !== i) : [...open, i]);
  const list = (ws: string[]) => new Intl.ListFormat("en", { type: "conjunction" }).format(ws);
  const ruleSays = $derived(
    (open.length
      ? `Runs by itself with any value in place of ${list(open.toSorted((a, b) => a - b).map((i) => argv[i] ?? ""))}; every other word stays exactly as it is.`
      : "Only exactly this command runs by itself again. Press a word to let it differ.") +
      (c.command?.effect === "read" || c.command?.effect === "add"
        ? ` You agree it only ${c.command.effect}s: it runs at once, without a backup.`
        : ` Each run backs ${title} up first and is undone when ${title} is not healthy after it.`),
  );
  const EXPECT = { read: "only to read", add: "only to add something new", change: "to change something", delete: "to delete something" } as const;

  // "Later" holds on every device (E-532); the change itself just waits on.
  const item = $derived(`change:${c.name}`);
  const put = $derived(inbox.later.find((i) => i.id === item));
  const when = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "long", hour: "2-digit", minute: "2-digit" });
  let lateFailed = $state<unknown>("");
  async function later(until?: Date) {
    busy = true;
    lateFailed = "";
    try {
      await inbox.putOff(item, until);
    } catch (e) {
      lateFailed = e;
    } finally {
      busy = false;
    }
  }

  async function decide(verb: "approve" | "reject") {
    busy = true;
    failed = "";
    last = verb;
    try {
      const path = { params: { path: { name: c.name } } };
      const why = reason.trim();
      must(
        await (verb === "approve"
          ? api.POST("/v0/changes/{name}/approve", { ...path, body: { revision: c.revision ?? "", ...(draft ? { checks: draft } : {}), ...(edited ? { patch: edited } : {}), ...(trust ? { trust: { open } } : {}) } })
          : api.POST("/v0/changes/{name}/reject", why ? { ...path, body: { reason: why } } : path)),
      );
      ondecided();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
      declining = false;
    }
  }
</script>

{#if c.removal}
  <div class="prow" class:warn={c.deleteData}><span class="mt neu"><Icon name={c.deleteData ? "warn" : "files"} /></span><span class="nm">What goes, and what stays<small>{c.removal.says}{#if c.removal.lastBackup}{" "}The last one is from {full(c.removal.lastBackup)}.{/if}</small></span></div>
{/if}
<div class="prow">
  <span class="ld">{#if agent}<Mascot mood="ask" size={28} />{:else if c.requester.kind === "Operator"}<span class="mt neu"><Icon name="set" /></span>{:else}<span class="fa" data-i={initials(personName(c.requester.name))}></span>{/if}</span>
  <span class="nm">{who} {agent ? "recommends it" : "asks for it"}<small>{sentence(c.reason).replace(/^./, (x) => x.toUpperCase()) || (c.mayDecide ? "No reason given." : "An admin decides.")}</small></span>
  <span class="tr"><time datetime={c.createdAt}>{ago(c.createdAt)}</time></span>
</div>
{#if c.whyYou}
  <div class="prow"><span class="mt neu"><Icon name="user" /></span><span class="nm">Why it asks first<small>Because {c.whyYou.replace(/\.$/, "")}.</small></span></div>
{/if}
{#if c.command?.argv?.length && !c.command.trusted}
  <div class="prow"><span class="mt neu"><Icon name="warn" /></span><span class="nm">{who} expects it {EXPECT[c.command.effect]}<small>The platform cannot check that, so it backs {title} up first.</small></span></div>
{/if}
{#each all ? gets : gets.slice(0, few) as g (g.text)}
  <div class="prow" class:warn={g.warn}>
    <span class="mt neu"><Icon name={ICON[g.icon]} /></span>
    {#if g.detail}
      <details class="nm"><summary>{g.text}<Icon name="caret" size={12} /></summary><dl>{#each g.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl></details>
    {:else}<span class="nm">{g.text}</span>{/if}
  </div>
{/each}
{#if !all && gets.length > few}
  <div class="pline0 more"><button type="button" class="lk" onclick={() => (all = true)}>{gets.length - few} more {gets.length - few === 1 ? "thing" : "things"} {title} gets</button></div>
{/if}
{#if groups?.length}
  <div class="prow"><span class="mt neu"><Icon name="team" /></span><span class="nm">Open to {list(groups)}</span></div>
{/if}
{#if tried}
  <div class="prow" class:warn={c.tried?.phase === "Failed" || c.tried?.phase === "RolledBack"}><span class="mt neu"><Icon name="copy" /></span><span class="nm">{tried}</span></div>
{/if}

{#if c.mayDecide && admin && c.ruleOffer && !declining}
  <div class="frm opt">
    <label class="tick"><input type="checkbox" bind:checked={trust} disabled={busy} />From now on, let this command run in {title} without asking</label>
    {#if trust}
      <div class="words" role="group" aria-label="Words that may differ">
        {#each argv as w, i (i)}
          {#if openable.includes(i)}
            <button type="button" class="word" class:open={open.includes(i)} aria-pressed={open.includes(i)} aria-label={open.includes(i) ? `any value in place of ${w}` : `${w}, stays`} disabled={busy} onclick={() => toggle(i)}>{open.includes(i) ? "any" : w}</button>
          {:else}
            <code>{argvText([w])}</code>
          {/if}
        {/each}
      </div>
      <small aria-live="polite">{ruleSays}</small>
    {/if}
  </div>
{/if}

{#if draft}
  <div class="opt">
    <Checks checks={c.checks} onchange={(k, ok) => ((draft = k), (draftOk = ok))} />
    <p class="small">{draft.length ? `${onFail({ ...c, checks: draft as Change["checks"] })}.` : "No checks: the health check alone decides."} <button type="button" class="lk" onclick={() => (draft = null)}>Keep the proposed checks</button></p>
  </div>
{/if}
{#if edit !== null}
  <div class="frm opt">
    <label>The change as you approve it: another version or setting (its image is fixed again)
      <textarea class="code" bind:value={edit} rows="6" disabled={busy} spellcheck="false"></textarea>
    </label>
    {#if edited === null}<small class="bad">Not a valid change: it must be one JSON object.</small>{/if}
    <span><button type="button" class="lk" onclick={() => (edit = null)}>Keep the proposed change</button></span>
  </div>
{/if}
{#if c.mayDecide && declining}
  <div class="frm opt">
    <label>Why, optional{c.task && admin ? ": the agent that proposed it hears it" : ""}
      <textarea bind:value={reason} maxlength={1000} rows="2" disabled={busy} placeholder="e.g. Not during office hours; try after 18:00."></textarea>
    </label>
  </div>
{/if}

{#if c.mayDecide}
  <div class="pact">
    {#if declining}
      <button class="b no" disabled={busy} onclick={() => decide("reject")}>Yes, decline</button>
      <button class="b" disabled={busy} onclick={() => (declining = false)}>Keep it</button>
    {:else}
      <button class="b p" disabled={busy || (draft !== null && !draftOk) || edited === null} onclick={() => decide("approve")}>{edited ? "Yes, as edited" : draft ? "Yes, with these checks" : "Yes"}</button>
      <button class="b" disabled={busy} onclick={() => (declining = true)}>No</button>
      {#if !put}<button class="b q" disabled={busy} onclick={() => later(tomorrow())}>Later</button>{/if}
      {#if editable && !draft}<button type="button" class="lk more" onclick={() => ((draft = []), (draftOk = true))}>{c.checks.length ? "Change the checks" : "Add checks"}</button>{/if}
      {#if patchable && edit === null}<button type="button" class="lk" class:more={!editable || !!draft} onclick={startEdit}>Edit the change</button>{/if}
    {/if}
  </div>
{/if}
{#if c.mayDecide && put}<p class="small put" role="status">All right, it waits. I bring it up again {put.later ? when(put.later) : "soon"}. <button type="button" class="lk" disabled={busy} onclick={() => later()}>Bring back</button></p>{/if}
{#if lateFailed}<div class="ff"><Failure error={lateFailed} /></div>{/if}
{#if failed}<div class="ff"><Failure error={failed} doing="the decision on {title}, change {c.name}" onretry={() => decide(last)} /></div>{/if}

<style>
  .ld {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .prow.warn .nm {
    color: var(--warn-ink);
  }
  .prow.warn .mt {
    background: color-mix(in oklch, var(--warn) 16%, transparent);
    color: var(--warn-ink);
  }
  summary {
    display: flex;
    align-items: center;
    gap: 6px;
    list-style: none;
    cursor: pointer;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  details[open] summary :global(svg) {
    transform: rotate(180deg);
  }
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 2px 12px;
    margin: 6px 0 0;
    font-weight: 400;
    color: var(--t2);
  }
  dd {
    margin: 0;
  }
  .more {
    padding: 4px 0 0 44px;
  }
  .opt {
    margin: var(--s2) 0 0 44px;
  }
  .words {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: var(--t-cap);
  }
  .words code {
    overflow-wrap: anywhere;
  }
  .word {
    font: inherit;
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    background: var(--bg-page);
    padding: 2px 8px;
  }
  .word:hover {
    border-color: var(--ink);
  }
  .word.open {
    color: var(--warn-ink);
    border-color: color-mix(in oklch, var(--warn) 55%, transparent);
  }
  .frm.opt textarea {
    height: auto;
  }
  textarea.code {
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: var(--t-cap);
  }
  .pact {
    flex-wrap: wrap;
    align-items: center;
    padding-left: 44px;
  }
  .pact .lk {
    font-size: var(--t-sm);
  }
  .pact .more {
    margin-left: auto;
  }
  .pact .lk + .lk {
    margin-left: 12px;
  }
  .b.no {
    color: var(--bad);
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .put {
    margin: var(--s2) 0 0 44px;
  }
  .ff {
    margin-top: var(--s3);
  }
  @media (max-width: 720px) {
    .opt,
    .put,
    .pact {
      margin-left: 0;
      padding-left: 0;
    }
  }
</style>
