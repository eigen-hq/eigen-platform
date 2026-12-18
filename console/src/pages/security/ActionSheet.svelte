<script lang="ts">
  // One line of the audit log: who, when, what on, how it ended, the
  // agent's task, and for an admin what it did to the app's figures.
  import type { components } from "../../lib/api/schema";
  import { failed as notDone, said } from "../../lib/audit";
  import { targetHref } from "../../lib/auditview";
  import { itemPath } from "../../lib/route";
  import { failureAsk } from "../../lib/task";
  import { localTimes } from "../../lib/time";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Impact from "./Impact.svelte";
  import "../../ds/page/sheet.css";

  type Action = components["schemas"]["Action"];
  let { a, admin, person, word, onclose }: { a: Action; admin: boolean; /** Who did it, by name. */ person: string; /** What it acted on, in words. */ word: (target: string) => string; onclose: () => void } = $props();

  const END = { succeeded: "Done", accepted: "Waits for an approval", failed: "Did not go through", rolledBack: "Rolled back" } as const;
  const KIND = { person: "a person", agent: "an agent", machine: "a machine", operator: "the operator, on its own or after an approval" } as const;
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit" });
  const charted = $derived(a.targets.find((t) => t.startsWith("app/") || t.startsWith("node/")));
  let impact = $state<{ id: string; target: string } | null>(null);
</script>

<Sheet title={said(a.action)} icon="log" wide {onclose}>
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{person}, {KIND[a.actorKind]} · {full(a.startedAt)}</span>
      <span class="ap-z"><span class="zs {notDone(a) ? 'warn' : a.outcome || a.endedAt ? '' : 'off'}"><i></i>{a.outcome ? END[a.outcome] : a.endedAt ? "Ended without a result" : "Still running"}</span>{#if a.endedAt}<span>ended {full(a.endedAt)}</span>{/if}</span>
    </div>
  </div>
  {#if a.detail}<p class="sh-p">{localTimes(a.detail)}</p>{/if}
  {#if a.security}<p class="sec">{a.security}</p>{/if}
  <div class="pcard">
    {#each a.targets as t (t)}
      {@const href = targetHref(t)}
      {@const k = t.split("/")[0]}
      <Row icon={k === "app" ? "apps" : k === "user" ? "user" : k === "node" ? "server" : k === "group" ? "team" : "log"} title={word(t)} note={k === "change" ? "the change, with its plan and its way back" : ({ app: "the app", user: "the person", node: "the machine", group: "the group" }[k ?? ""] ?? "what it acted on")} {href}>
        {#snippet trail()}{#if href}<Icon name="go" size={14} />{/if}{/snippet}
      </Row>
    {:else}
      <Row icon="home" title="The cell" note="nothing named" />
    {/each}
    {#if a.task}
      <Row title="The task it acted in" note="what the agent understood, checked and did" href={itemPath("/agents", a.task)}>
        {#snippet lead()}<Mascot mood="neutral" size={32} />{/snippet}
        {#snippet trail()}<Icon name="go" size={14} />{/snippet}
      </Row>
    {/if}
  </div>
  {#if admin && impact}
    <Impact id={impact.id} target={impact.target} onpick={(id) => (impact = { id, target: impact!.target })} />
  {/if}
  <div class="ap-a">
    {#if admin && charted && !impact}<button class="b" onclick={() => (impact = { id: a.id, target: charted })}>What it did to {word(charted)}</button>{/if}
    {#if ask.can && notDone(a)}<button class="b" onclick={() => (onclose(), ask.open(failureAsk([`An action in the audit log did not go through: "${said(a.action)}", by ${person}, on ${a.targets.map(word).join(", ") || "the cell"}, ${full(a.startedAt)}.`], a.detail, "Why did it not go through, and what should we do?"), "Audit log", true))}><Icon name="chat" size={14} />Find out why</button>{/if}
  </div>
  <Tech cells={[["Record", a.id], ["Operation", a.action], ["Actor", `${a.actorKind}: ${a.actor}`], ["On", a.targets.join(", ") || "cell"], ...(a.task ? [["Task", a.task] as [string, string]] : []), ["Started", a.startedAt]]} />
</Sheet>

<style>
  .sec {
    margin: 0 0 var(--s3);
    padding-left: 12px;
    border-left: 2px solid var(--warn);
    font-size: var(--t-sm);
  }
</style>
