<script lang="ts">
  // An install on its way (E-577): three stations the platform reports,
  // asked, set up, answering; the one it is at is alive, and the last one
  // is the happy one.
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Wires from "../../../ds/viz/Wires.svelte";

  let { at, room = false }: { /** 0: asked, 1: being set up, 2: it answers. */ at: 0 | 1 | 2; /** It waits for room (E-790). */ room?: boolean } = $props();
  const STEPS = $derived<{ icon: IconName; title: string }[]>([{ icon: "check", title: "Asked" }, room ? { icon: "server", title: "Waits for room" } : { icon: "tools", title: "Setting up" }, { icon: "globe", title: "Answers" }]);
</script>

<ol aria-label="How far the install is">
  <Wires wires={[1, 2].map((i) => ({ from: `${i - 1}`, to: `${i}`, state: i <= at ? "works" : "rest" }))} />
  {#each STEPS as s, i (s.title)}
    <li class:done={i < at || at === 2} class:now={i === at && at < 2} aria-current={i === at ? "step" : undefined}><span data-at={`${i}`}><Icon name={i < at || at === 2 ? "check" : s.icon} size={18} /></span><b>{s.title}</b></li>
  {/each}
</ol>

<style>
  ol {
    list-style: none;
    margin: var(--s5) 0 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    position: relative;
  }
  li {
    display: grid;
    justify-items: center;
    gap: 10px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  li span {
    position: relative;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .done,
  .now {
    color: var(--ink);
  }
  .done span {
    background: var(--ink);
    color: var(--bg-page);
  }
  .now span {
    border: 2.5px solid transparent;
    background: linear-gradient(var(--surface), var(--surface)) padding-box, conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
  }
  b {
    font-weight: 600;
  }
  @media (prefers-reduced-motion: no-preference) {
    .now span {
      animation: ang 2.6s linear infinite;
    }
  }
</style>
