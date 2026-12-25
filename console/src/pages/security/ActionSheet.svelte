<script lang="ts">
  // One line of the audit log: who, when, what on, how it ended, the
  // agent's task, and for an admin what it did to the app's figures. One
  // that tells of an incident says whether it is over and what the agent did.
  // What an agent did for one answer is shown whole and goes back whole,
  // whichever of its entries is open (E-1040).
  import { onMount } from "svelte";
  import { api } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { took } from "../../lib/apps";
  import { failed as notDone, incident } from "../../lib/audit";
  import { targetHref } from "../../lib/auditview";
  import { deedLine, goes } from "../../lib/deed";
  import { itemPath } from "../../lib/route";
  import { failureAsk } from "../../lib/task";
  import { localTimes } from "../../lib/time";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Changed from "../../ds/talk/Changed.svelte";
  import Impact from "./Impact.svelte";

  type Action = components["schemas"]["Action"];
  let { a, near, admin, person, word, onback, onclose }: { a: Action; /** What else the page has read of the record. */ near: Action[]; admin: boolean; /** Who did it, by name. */ person: string; /** What it acted on, in words. */ word: (target: string) => string; /** Reads the record again. */ onback: () => Promise<void>; onclose: () => void } = $props();

  const END = { succeeded: "Done", accepted: "Waits for an approval", failed: "Did not go through", rolledBack: "Rolled back" } as const;
  const KIND = { person: "a person", agent: "an agent", machine: "a machine", operator: "by itself" } as const;
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit" });
  const charted = $derived(a.targets.find((t) => t.startsWith("app/") || t.startsWith("node/")));
  const open = $derived(incident(a) && !a.endedAt);
  const ended = $derived.by(() => {
    if (incident(a)) return a.endedAt ? `Over, after ${took((Date.parse(a.endedAt) - Date.parse(a.startedAt)) / 1000)}` : "Not over yet";
    return a.outcome ? END[a.outcome] : a.endedAt ? "Ended without a result" : "Still running";
  });
  function findOut() {
    const what = incident(a)
      ? ([`Something broke: "${deedLine(a, word)}", from ${full(a.startedAt)}${a.endedAt ? ` to ${full(a.endedAt)}` : ", and it is not over yet"}. What it was on, and what it was:`, "Why did this happen, and what keeps it from happening again?"] as const)
      : ([`An action in the audit log did not go through: "${deedLine(a, word)}", by ${person}, ${full(a.startedAt)}. What it was on, and why it ended:`, "Why did it not go through, and what should we do?"] as const);
    ask.after(onclose, failureAsk([what[0]], [a.targets.join(", ") || "the cell", a.detail].filter(Boolean).join("\n"), what[1]), "Audit log", true);
  }
  let impact = $state<{ id: string; target: string } | null>(null);
  // The page may hold only some of what belongs to it.
  let read = $state<Action[] | null>(null);
  async function around() {
    if (!a.task || !a.run) return;
    const { data } = await api.GET("/v0/actions", { params: { query: { task: a.task } } });
    if (data) read = data.actions;
  }
  onMount(() => void around());
  const go = $derived(goes((read ?? near).filter((x) => x.parts || x.id === a.id).toReversed()).find((g) => g.some((x) => x.id === a.id)) ?? [a]);
  async function back() {
    await onback();
    await around();
  }
  const over = $derived(go.at(-1)!.endedAt ?? a.endedAt);
  // What was made and is taken back again has no page any more.
  const gone = $derived(go.flatMap((x) => (x.undo === "done" ? (x.parts ?? []) : [])).filter((p) => !p.stays && /^create(User|Group)$/.test(p.action)).flatMap((p) => p.targets));
  // What was called says the headline.
  const on = $derived([...new Set(go.flatMap((x) => x.targets))].filter((t) => !t.startsWith("operation/")));
</script>

<Sheet title={deedLine(go, word)} icon="log" wide {onclose}>
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{person}, {KIND[a.actorKind]} · {full(a.startedAt)}</span>
      <span class="ap-z"><span class="zs {notDone(a) || open ? 'warn' : a.outcome || a.endedAt ? '' : 'off'}"><i></i>{ended}</span>{#if over}<span>ended {full(over)}</span>{/if}</span>
    </div>
  </div>
  {#if a.detail && !a.parts}<p class="sh-p">{localTimes(a.detail)}</p>{/if}
  {#if a.security}<p class="sec">{a.security}</p>{/if}
  {#if a.parts || (admin && a.undo)}<div class="did"><Changed {go} may={admin} says={go.length > 1 ? "All that was done in one go" : "What was done"} title={(app) => word(`app/${app}`)} onback={back} /></div>{/if}
  <div class="pcard">
    {#each on as t (t)}
      {@const href = gone.includes(t) ? undefined : targetHref(t)}
      {@const k = t.split("/")[0]}
      <Row icon={k === "app" ? "apps" : k === "user" ? "user" : k === "node" ? "server" : k === "group" ? "team" : "log"} title={word(t)} {href}>
        {#snippet trail()}{#if href}<Icon name="go" size={14} />{/if}{/snippet}
      </Row>
    {:else}
      <Row icon="home" title="The cell" />
    {/each}
    {#if a.task}
      <Row title={incident(a) ? "What the agent found and did" : "The task it acted in"} href={itemPath("/agents", a.task)}>
        {#snippet lead()}<Mascot mood="neutral" size={32} />{/snippet}
        {#snippet trail()}<Icon name="go" size={14} />{/snippet}
      </Row>
    {/if}
  </div>
  {#if admin && impact}
    <Impact id={impact.id} target={impact.target} onpick={(id) => (impact = { id, target: impact!.target })} />
  {/if}
  <div class="ap-a">
    {#if open && a.action === "noticeAttack"}<a class="b p" href="/malware">Decide what happens to it</a>{/if}
    {#if admin && charted && !impact}<button class="b" onclick={() => (impact = { id: a.id, target: charted })}>What it did to {word(charted)}</button>{/if}
    {#if ask.can && (notDone(a) || (incident(a) && !a.task))}<button class="b" onclick={findOut}><Icon name="chat" size={14} />Find out why</button>{/if}
  </div>
  <Tech cells={[["Record", a.id], ["Operation", a.action], ["Actor", `${a.actorKind}: ${a.actor}`], ["On", a.targets.join(", ") || "cell"], ...(a.task ? [["Task", a.task] as [string, string]] : []), ["Started", a.startedAt]]} />
</Sheet>

<style>
  .did {
    margin-bottom: var(--s3);
  }
  .sec {
    margin: 0 0 var(--s3);
    padding-left: 12px;
    border-left: 2px solid var(--warn);
    font-size: var(--t-sm);
  }
</style>
