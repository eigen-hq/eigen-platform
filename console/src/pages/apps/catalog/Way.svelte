<script lang="ts">
  // An install on its way (E-577): three stations the platform reports,
  // asked, set up, answering; the one it is at is alive, and the last one
  // is the happy one.
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";

  let { at }: { /** 0: asked, 1: being set up, 2: it answers. */ at: 0 | 1 | 2 } = $props();
  const STEPS: { icon: IconName; title: string }[] = [{ icon: "check", title: "Asked" }, { icon: "tools", title: "Setting up" }, { icon: "globe", title: "Answers" }];
</script>

<ol aria-label="How far the install is">
  {#each STEPS as s, i (s.title)}
    <li class:done={i < at || at === 2} class:now={i === at && at < 2} aria-current={i === at ? "step" : undefined}><span><Icon name={i < at || at === 2 ? "check" : s.icon} size={18} /></span><b>{s.title}</b></li>
  {/each}
</ol>

<style>
  ol {
    list-style: none;
    margin: var(--s5) 0 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(3, 1fr);
  }
  li {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 10px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  li + li::before {
    content: "";
    position: absolute;
    right: calc(50% + 30px);
    left: calc(-50% + 30px);
    top: 21px;
    height: 1.5px;
    background: var(--line);
    transform-origin: 0 50%;
  }
  li + li:is(.done, .now)::before {
    background: var(--ink);
  }
  span {
    position: relative;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .done,
  .now {
    color: var(--ink);
  }
  .done span {
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: none;
  }
  .now span {
    border: 2.5px solid transparent;
    box-shadow: none;
    background: linear-gradient(var(--surface), var(--surface)) padding-box, conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
  }
  b {
    font-weight: 600;
  }
  @media (prefers-reduced-motion: no-preference) {
    .now span {
      animation: ang 2.6s linear infinite;
    }
    li + li:is(.done, .now)::before {
      animation: growx 0.5s var(--ease) both;
    }
  }
</style>
