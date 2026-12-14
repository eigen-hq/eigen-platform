<script lang="ts">
  // Sign-ins per day as pairs of bars, today on the right: the sign-ins
  // filled, the tries that failed outlined beside them.
  import { day } from "../../lib/time";

  let { days }: { days: { day: string; signIns: number; people: number; failed: number }[] } = $props();
  const top = $derived(Math.max(1, ...days.map((d) => Math.max(d.signIns, d.failed))));
  const h = (v: number) => `${v ? Math.max(4, Math.round((v / top) * 100)) : 0}%`;
  const said = $derived(`Sign-ins of the last ${days.length} days: ${days.reduce((n, d) => n + d.signIns, 0)} sign-ins, ${days.reduce((n, d) => n + d.failed, 0)} failed tries`);
</script>

<div class="sib" role="img" aria-label={said}>
  {#each days as d, i (d.day)}
    <span class:on={i === days.length - 1} title="{day(d.day)}: {d.signIns} sign-ins by {d.people} {d.people === 1 ? 'person' : 'people'}, {d.failed} failed"><i style:height={h(d.signIns)}></i><i class="f" style:height={h(d.failed)}></i></span>
  {/each}
</div>
<div class="lg"><span><i></i>signed in</span><span><i class="f"></i>failed</span><span class="r">The last {days.length} days, today on the right</span></div>

<style>
  .sib {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 72px;
    margin: var(--s4) 0 0;
  }
  .sib span {
    flex: 1 1 0;
    display: flex;
    align-items: flex-end;
    gap: 1px;
    height: 100%;
    min-width: 0;
  }
  .sib i {
    flex: 1 1 0;
    border-radius: var(--r-2, 2px) var(--r-2, 2px) 0 0;
    background: color-mix(in oklch, var(--viz) 30%, transparent);
    animation: rise 0.3s var(--ease) both;
  }
  .sib i.f {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 30%, transparent);
  }
  .sib .on i {
    background: var(--viz);
  }
  .sib .on i.f {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .lg {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    align-items: center;
    font-size: var(--t-micro);
    color: var(--mute);
    margin: 8px 0 var(--s3);
  }
  .lg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .lg i {
    width: 8px;
    height: 8px;
    border-radius: 2px;
    background: var(--viz);
  }
  .lg i.f {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .lg .r {
    margin-left: auto;
  }
</style>
