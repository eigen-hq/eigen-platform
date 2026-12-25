<script lang="ts">
  // What the cell proves to an auditor since a time (E-607), in an agent's
  // answer: the ring of its parts, what to fix first, and Download, which
  // makes the package as the Evidence page does.
  import { api, must } from "../../../lib/api/client";
  import { downloadEvidence, headOf, shortPrint } from "../../../lib/evidence";
  import { dayIn } from "../../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import ProofRing from "../../viz/ProofRing.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, Reading, type Props } from "./read.svelte";

  let { b, onhide }: Props = $props();
  const admin = isAdmin();
  const since = $derived(b.subject ?? "");
  // The year from since at most, as the agent answered it: a block keeps showing it as time goes by.
  const until = $derived(since ? new Date(Math.min(Date.now(), Date.parse(since) + 366 * 86_400_000)).toISOString() : undefined);

  const r = new Reading(() => api.GET("/v0/evidence", { params: { query: { since, until } } }).then(must), () => onhide());
  const act = new Act(r.run);
  const fix = (s: NonNullable<typeof r.data>) => s.sections.flatMap((x) => x.gaps).slice(0, 3);
</script>

<Frame {r} {act} reading="reading the proof since {since ? dayIn(since) : 'then'}" doing="the proof since {since ? dayIn(since) : 'then'}" gone="The evidence is gone.">
  {#snippet children(s)}
    {@const h = headOf(s)}
    <div class="pf">
      <ProofRing size={112} parts={s.sections.map((x) => ({ key: x.key, title: x.title, state: x.state, gaps: x.gaps.length }))} />
      <div>
        <b>{h.sub}</b>
        {#if fix(s).length}
          <ul>
            {#each fix(s) as g (g.text)}<li><a class="lk" href={g.page}>{g.text}</a></li>{/each}
          </ul>
        {/if}
      </div>
    </div>
    {#if admin}
      <div class="pact">
        <button
          type="button"
          class="b p"
          disabled={!!act.busy}
          onclick={() =>
            act.run("make", async () => {
              const m = await downloadEvidence(since, until);
              return `Saved ${m.file}${m.fingerprint ? `; its fingerprint ${shortPrint(m.fingerprint)} is in the audit log` : ""}.`;
            })}><Icon name="out" size={14} />{act.busy ? "Making the package" : "Download the proof"}</button
        >
        <a class="b q" href="/evidence">Open Evidence ›</a>
      </div>
    {/if}
  {/snippet}
</Frame>

<style>
  .pf {
    display: grid;
    grid-template-columns: 112px minmax(0, 1fr);
    gap: var(--s4);
    align-items: center;
  }
  b {
    font-weight: 600;
  }
  ul {
    margin: 6px 0 0;
    padding-left: 18px;
    font-size: var(--t-sm);
  }
  li + li {
    margin-top: 2px;
  }
</style>
