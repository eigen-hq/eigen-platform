<script lang="ts">
  // One change waiting for a yes, as a row: who asked, what happens to which
  // app, why; the plan (steps, risk, what protects it) opens below. Who
  // decides is the API's to say (mayDecide): anyone else sees the plan alone.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import { argvText, backupOf, checkLine, grants, groupsOf, headline, onFail, pinOf, rollbackLine, safety, shortDigest, steps, triedLine, type Change } from "../lib/change";
  import { itemPath } from "../lib/route";
  import { ago } from "../lib/time";
  import type { components } from "../lib/api/schema";
  import Avatar from "../lib/ui/Avatar.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import { agentIcon } from "../lib/ui/icons";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import CheckEditor from "./CheckEditor.svelte";
  import Grants from "./Grants.svelte";

  let {
    change: c,
    title,
    admin,
    app,
    ondecided,
  }: { change: Change; title: string; admin: boolean; app?: { name: string; spec?: unknown }; ondecided: () => void } = $props();
  let busy = $state(false);
  let declining = $state(false);
  // An admin's yes may let this command run by itself in the app from now
  // on (E-531): every word stays as it is unless the admin opens it.
  let trust = $state(false);
  let open = $state<number[]>([]);
  const argv = $derived(c.command?.argv ?? []);
  const openable = $derived(c.ruleOffer?.openable ?? []);
  const toggle = (i: number) => (open = open.includes(i) ? open.filter((j) => j !== i) : [...open, i]);
  const list = (ws: string[]) => new Intl.ListFormat("en", { type: "conjunction" }).format(ws);
  // The rule in words, before the yes.
  const ruleSays = $derived(
    (open.length
      ? `Runs by itself with any value in place of ${list(open.toSorted((a, b) => a - b).map((i) => argv[i] ?? ""))}; every other word stays exactly as it is.`
      : "Only exactly this command runs by itself again. Press a word to let it differ.") +
      (c.command?.effect === "read" || c.command?.effect === "add"
        ? ` You agree it only ${c.command.effect}s: it runs at once, without a backup.`
        : ` Each run backs ${title} up first and is undone when ${title} is not healthy after it.`),
  );
  let plan = $state(false);
  let failed = $state<unknown>("");
  // Why the person declines, if they say: the agent hears it (E-178).
  let reason = $state("");
  // The checks as the decider edits them, sent with the approval (E-313);
  // null keeps the proposed ones.
  let draft = $state<components["schemas"]["Check"][] | null>(null);
  let draftOk = $state(true);
  const editable = $derived(c.mayDecide && ["update", "install", "restart"].includes(c.action));
  // The update's patch as the decider edits it, sent with the approval
  // (E-527); null keeps the proposed one. Its image is fixed again, so the
  // proposal's digests stay out.
  let edit = $state<string | null>(null);
  // The API says where an edit can go through (E-527).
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
    plan = true;
  }

  async function decide(verb: "approve" | "reject") {
    busy = true;
    failed = "";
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

  const agent = $derived(c.requester.kind === "Agent");
  const who = $derived(agent ? `${c.requester.name[0]!.toUpperCase()}${c.requester.name.slice(1)}` : c.requester.name);
  const groups = $derived(groupsOf(c));
  const version = $derived(c.action === "update" && c.patch && typeof (c.patch as Record<string, unknown>).version === "string" ? String((c.patch as Record<string, unknown>).version) : "");
  // The image the version was fixed to when it was asked for (E-417).
  const pin = $derived(pinOf(c));
  const shown = $derived(c.replace ?? c.patch);
  const patch = $derived(shown && Object.keys(shown).length ? JSON.stringify(shown, null, 2) : "");
  const loss = $derived(rollbackLine(draft ? { ...c, checks: draft as Change["checks"] } : c));
  const tried = $derived(triedLine(c));
</script>

<article class="slip" aria-label={headline(c, title)}>
  <div class="in">
  <div class="who">
    {#if agent}<Tile icon={agentIcon(c.requester.name)} tone="agent" size={30} />{:else}<Avatar name={who} size={30} />{/if}
    <span>
      <strong>{agent ? `${who} agent` : who}</strong>
      <small>{c.mayDecide ? "Waiting for you" : "Waiting for an admin"}</small>
    </span>
  </div>
  <div class="what">
    <Logo app={app ?? { name: c.app }} {title} />
    <span class="txt">
      <span class="head">{headline(c, title).replace(/ to \S+$/, version ? "" : "$&")}{#if version}<span class="mono ver">to {version}</span>{/if}{#if pin}<span class="pin" title={pin}><Icon name="lock" size={11} stroke={2.2} /><span>image <span class="mono">{shortDigest(pin)}</span> fixed now</span></span>{/if}</span>
      <span class="why">{c.reason || `${agent ? "Proposed" : "Asked for"} ${ago(c.createdAt)}.`}</span>
      {#if c.command?.argv?.length && !c.command.trusted}
        <span class="expect">{agent ? who : "Whoever asked"} expects it {({ read: "only to read", add: "only to add something new", change: "to change something", delete: "to delete something" })[c.command.effect]}. The platform cannot check that, so it backs the app up first.</span>
      {/if}
    </span>
  </div>
  <div class="act">
    {#if c.mayDecide && declining}
      <Button kind="warn" disabled={busy} onclick={() => decide("reject")}>Yes, decline</Button>
      <Button kind="plain" disabled={busy} onclick={() => (declining = false)}>Keep it</Button>
    {:else if c.mayDecide}
      <Button disabled={busy || (draft !== null && !draftOk) || edited === null} onclick={() => decide("approve")}>{edited ? "Approve as edited" : draft ? "Approve with these checks" : "Approve"}</Button>
      <Button kind="outline" disabled={busy} onclick={() => (declining = true)}>Decline</Button>
    {/if}
    <Button kind="plain" aria-expanded={plan} onclick={() => (plan = !plan)}>{plan ? "Hide the plan" : "See the plan"}</Button>
  </div>
  {#if c.mayDecide && admin && c.ruleOffer && !declining}
    <div class="trust">
      <label><input type="checkbox" bind:checked={trust} disabled={busy} /> <span>From now on, let this command run in {title} without asking</span></label>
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
        <p class="said" aria-live="polite">{ruleSays}</p>
      {/if}
    </div>
  {/if}
  {#if c.mayDecide && declining}
    <label class="field reason">Why, optional{c.task && admin ? ": the agent that proposed it hears it" : ""}
      <textarea bind:value={reason} maxlength={1000} rows="2" disabled={busy} placeholder="e.g. Not during office hours; try after 18:00."></textarea>
    </label>
  {/if}
  {#if failed}<div class="failbox"><Failure error={failed} /></div>{/if}
  {#if plan}
    <div class="plan">
      <ol aria-label="What happens after a yes">
        {#each steps(c) as s, i (s)}<li><span class="mono">{i + 1}</span>{s}</li>{/each}
      </ol>
      <p class="facts">
        <Tag tone={c.risk === "low" ? "neutral" : "warn"}>{c.risk} risk</Tag>
        <span><Icon name="shield" size={13} stroke={2} />{safety(c)}</span>
        {#if c.action === "restore"}<span><Icon name="restore" size={13} stroke={2} />Back to {backupOf(c)}</span>{/if}
        {#if groups}<span><Icon name="users" size={13} stroke={2} />Open to {groups.length ? groups.join(", ") : "everyone"}</span>{/if}
        {#if pin}<span><Icon name="lock" size={13} stroke={2} />Runs exactly this image, even if its tag moves later{c.action === "update" ? "; a rollback brings back the one running now" : ""}</span>{/if}
      </p>
      {#if tried}<p class="loss" class:warn={c.tried?.phase === "Failed" || c.tried?.phase === "RolledBack"}><Icon name="copy" size={13} stroke={2} />{tried}.</p>{/if}
      {#if loss}<p class="loss" class:warn={c.rollback?.kind === "restore" || !!c.rollback?.keeps?.length}><Icon name="restore" size={13} stroke={2} />{loss}.</p>{/if}
      {#if grants(c).length}<Grants items={grants(c)} />{/if}
      {#if draft}
        <div class="checks">
          <CheckEditor checks={c.checks} onchange={(k, ok) => ((draft = k), (draftOk = ok))} />
          <p>{draft.length ? `${onFail({ ...c, checks: draft as Change["checks"] })}.` : "No checks: the health check alone decides."}</p>
          <span><Button kind="plain" size="sm" onclick={() => (draft = null)}>Keep the proposed checks</Button></span>
        </div>
      {:else if c.checks.length || editable}
        <div class="checks">
          {#if c.checks.length}
            <ul aria-label="Checks after the health check">
              {#each c.checks as k, i (i)}<li><Icon name="pulse" size={13} stroke={2} />{checkLine(k)}</li>{/each}
            </ul>
            <p>{onFail(c)}.</p>
          {/if}
          {#if editable}<span><Button kind="outline" size="sm" onclick={() => ((draft = []), (draftOk = true))}>{c.checks.length ? "Edit the checks" : "Add checks"}</Button></span>{/if}
        </div>
      {/if}
      {#if edit !== null}
        <div class="checks">
          <label class="field">The change as you approve it: another version or setting (the image of a version is fixed again)
            <textarea class="mono" bind:value={edit} rows="6" disabled={busy} spellcheck="false"></textarea>
          </label>
          {#if edited === null}<p>Not a valid change: it must be one JSON object.</p>{/if}
          <span><Button kind="plain" size="sm" onclick={() => (edit = null)}>Keep the proposed change</Button></span>
        </div>
      {:else if patch}
        <details class="raw"><summary>{c.replace ? "The whole manifest it writes (a null stays a null)" : c.action === "install" ? "The manifest" : "The exact change"}</summary><pre class="mono">{patch}</pre></details>
        {#if patchable}<span><Button kind="outline" size="sm" onclick={startEdit}>Edit the change</Button></span>{/if}
      {/if}
      <p class="ref">
        <span class="mono">{c.name}</span>, {agent ? "proposed" : "asked"} {ago(c.createdAt)}
        {#if c.task && admin}<a class="go" href={itemPath("/agents", c.task)}>How the agent got there<Icon name="right" size={13} stroke={2} /></a>{/if}
      </p>
    </div>
  {/if}
  </div>
</article>

<style>
  /* The slip sizes itself by the room it gets (a list row, an option box),
     not by the window. */
  .slip {
    container-type: inline-size;
    background: var(--color-surface);
  }
  .in {
    display: grid;
    grid-template-columns: 200px minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px 24px;
    padding: 20px 22px;
  }
  .who,
  .what {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }
  .what {
    gap: 14px;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-agent-ink);
  }
  .txt {
    min-width: 0;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 10px;
    font-size: 15px;
    font-weight: 500;
  }
  .ver {
    font-size: 12.5px;
    font-weight: 400;
    color: var(--color-text);
  }
  .pin {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12.5px;
    font-weight: 400;
    color: var(--color-text);
  }
  .why {
    display: block;
    margin-top: 2px;
    color: var(--color-text);
  }
  .expect {
    display: block;
    margin-top: 2px;
    color: var(--color-muted);
  }
  .trust {
    grid-column: 2 / -1;
    display: grid;
    gap: 8px;
    color: var(--color-muted);
  }
  .trust label {
    display: flex;
    gap: 8px;
    align-items: baseline;
  }
  .words {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
    font-family: var(--font-mono);
    font-size: 13px;
  }
  .words code {
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .word {
    font: inherit;
    color: var(--color-text);
    background: var(--color-surface-2);
    border: 1px solid var(--color-chip-line);
    border-radius: var(--radius-control);
    padding: 2px 8px;
    cursor: pointer;
  }
  .word:hover {
    background: var(--color-hover);
  }
  .word.open {
    color: var(--color-warn-text);
    background: var(--color-warn-bg);
    border: 1px dashed var(--color-warn-edge);
  }
  .said {
    margin: 0;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .failbox,
  .reason,
  .plan {
    grid-column: 2 / -1;
    margin: 0;
  }
  .reason textarea {
    resize: vertical;
    font-family: inherit;
  }
  .plan {
    display: grid;
    gap: 14px;
    padding-top: 6px;
  }
  ol {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  ol li {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 30px;
    padding: 0 12px 0 6px;
    border: 1px solid var(--color-chip-line);
    border-radius: var(--radius-control);
    font-size: 13px;
  }
  ol li span {
    width: 20px;
    height: 20px;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: var(--color-tile);
    font-size: 11px;
    color: var(--color-text);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 18px;
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .facts > span {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .loss {
    display: flex;
    align-items: baseline;
    gap: 7px;
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .loss :global(svg) {
    flex: none;
    align-self: center;
  }
  .loss.warn {
    color: var(--color-warn-text);
  }
  .checks {
    display: grid;
    gap: 6px;
    font-size: 13px;
  }
  .checks ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .checks li {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .checks p {
    margin: 0;
    color: var(--color-muted);
  }
  pre {
    margin: 0;
    padding: 12px 14px;
    border-radius: var(--radius-tile);
    background: var(--color-surface-2);
    border: 1px solid var(--color-hairline);
    font-size: 12px;
    overflow-x: auto;
  }
  .ref {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 14px;
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  @container (max-width: 760px) {
    .in {
      grid-template-columns: minmax(0, 1fr);
    }
    .failbox,
    .reason,
    .trust,
    .plan {
      grid-column: 1;
    }
  }
  .raw summary {
    cursor: pointer;
    font-size: 13px;
    color: var(--color-text);
  }
  .raw pre {
    margin-top: 8px;
  }
  .failbox :global(.failure) {
    margin: 0;
  }
</style>
