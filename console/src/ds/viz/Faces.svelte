<script lang="ts">
  // The people and agents with access: initials in a row, then the agents' faces.
  import Mascot from "@cell/ui/Mascot.svelte";
  let { people, agents = [] }: { people: { initials: string; name: string }[]; agents?: string[] } = $props();
</script>

<div class="vf">
  <span class="fs">
    {#each people as p, i (i)}<span class="fa" style:z-index={people.length - i} style:--j={i} title={p.name} data-i={p.initials}></span>{/each}
  </span>
  {#if agents.length}
    <span class="ags">{#each agents.slice(0, 3) as a, i (i)}<span title="Agent {a}"><Mascot mood="neutral" size={25} ring /></span>{/each}</span>
  {/if}
</div>

<style>
  .vf {
    display: flex;
    align-items: center;
    width: 100%;
    min-width: 0;
    height: 25px;
  }
  .fs {
    display: flex;
    flex-wrap: wrap;
    row-gap: 12px;
    height: 28px;
    padding: 2px;
    margin: -2px;
    overflow: hidden;
    min-width: 0;
  }
  .fa {
    width: 24px;
    height: 24px;
    flex: none;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-mark);
    font-weight: 600;
    letter-spacing: 0;
    box-shadow: 0 0 0 1.5px var(--surface);
    animation: pop 0.4s calc(0.3s + var(--j, 0) * 45ms) var(--ease) both;
  }
  .fa + .fa {
    margin-left: -4px;
  }
  .ags {
    display: flex;
    gap: 2px;
    margin-left: 8px;
    flex: none;
  }
  @container sheet (max-width: 611px) {
    .vf {
      justify-content: flex-end;
    }
    .fa {
      width: 21px;
      height: 21px;
    }
    .fa + .fa {
      margin-left: -2px;
    }
    .ags {
      gap: 0;
      margin-left: 4px;
    }
    .ags span + span {
      margin-left: -8px;
    }
  }
</style>
