<script lang="ts">
  // How the console looks, for the person: the looks as small live pictures
  // of the console, in the tone they picked. A tap puts one on; every knob
  // is in the Appearance panel.
  import { derive } from "@cell/ui/derive";
  import { applyPreset, LEVELS, PRESETS } from "@cell/ui/knobs";
  import { theme, type Mode } from "@cell/ui/theme";
  import { look } from "../../shell/look.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";

  // What people read: the code knows a look by its key and a tone by its mode.
  const LOOKS: Record<string, string> = { Eigen: "Eigen", Website: "Website", Quieter: "Quieter", Warm: "Warm", Cool: "Cool", Contrast: "Contrast", Monochrome: "Monochrome" };
  const TONES: Record<Mode, string> = { light: "light", dark: "dark", system: "like your device" };
  const MODES: [Mode, string][] = [["light", "Light"], ["dark", "Dark"], ["system", "Auto"]];

  const previews = $derived(Object.keys(PRESETS).map((name) => ({ name, vars: derive(applyPreset(name, theme.knobs), theme.dark).vars })));
  // A preview carries its own look as variables on its element.
  const wear = (vars: Record<string, string>) => (el: HTMLElement) => {
    for (const [k, v] of Object.entries(vars)) el.style.setProperty(k, v);
  };
  const level = $derived(LEVELS.find((l) => l.level === theme.level)!);
</script>

<Section icon="palette" title="How the console looks" wide statement={theme.preset ? `${LOOKS[theme.preset] ?? theme.preset}, ${TONES[theme.mode]}` : "A look of your own"}>
  {#snippet link()}<button class="lk" onclick={() => (look.open = true)}>Adjust everything ›</button>{/snippet}
  <div class="looks" role="radiogroup" aria-label="Look">
    {#each previews as p (p.name)}
      <button type="button" role="radio" aria-checked={theme.preset === p.name} class:on={theme.preset === p.name} title={PRESETS[p.name]!.says} onclick={() => theme.pick(p.name)}>
        <span class="mini" {@attach wear(p.vars)} aria-hidden="true">
          <i class="bar"><i></i><i></i><i></i></i>
          <i class="page"><i class="sky"></i><i class="line"></i><i class="cards"><i><i class="grad"></i></i><i><i class="col h1"></i><i class="col h2"></i><i class="col h3"></i></i></i><i class="link"></i></i>
        </span>
        <b>{LOOKS[p.name] ?? p.name}</b>
      </button>
    {/each}
  </div>
  <div class="two">
    <div class="pline0"><span class="cap2">Light or dark</span><Seg label="Light or dark" options={MODES} bind:value={() => theme.mode, (v: Mode) => theme.setMode(v)} /></div>
    <div class="pline0"><span class="cap2" title={level.says}>How lively</span><Seg label="How lively" options={LEVELS.map((l): [string, string] => [String(l.level), l.name])} bind:value={() => String(theme.level), (v) => theme.setLevel(+v)} /></div>
  </div>
</Section>

<style>
  .looks {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(112px, 1fr));
    gap: 12px;
    margin: var(--s4) 0;
  }
  button {
    display: grid;
    gap: 8px;
    padding: 0;
    background: none;
    text-align: left;
  }
  button b {
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--mute);
  }
  button.on b {
    font-weight: 600;
    color: var(--ink);
  }
  button:focus-visible {
    outline: 0;
  }
  .mini {
    display: flex;
    height: 104px;
    border-radius: var(--r-md);
    overflow: hidden;
    background: var(--chrome);
    box-shadow: 0 0 0 1px var(--hl);
    transition: box-shadow var(--d1) var(--ease), translate var(--d2) var(--ease);
  }
  button:hover .mini {
    translate: 0 -2px;
  }
  button.on .mini,
  button:focus-visible .mini {
    box-shadow: 0 0 0 2px var(--bg-page), 0 0 0 4px var(--ink);
  }
  .mini i {
    display: block;
  }
  .bar {
    width: 20%;
    padding: 12px 6px;
  }
  .bar i {
    height: 3px;
    margin-bottom: 6px;
    border-radius: 2px;
    background: #fff;
    opacity: 0.35;
  }
  .bar i:first-child {
    opacity: 0.9;
  }
  .page {
    position: relative;
    flex: 1;
    display: grid !important;
    align-content: start;
    gap: 7px;
    padding: 12px 10px;
    border-radius: 10px 0 0 10px;
    background: var(--bg-page);
    overflow: hidden;
  }
  .page > * {
    position: relative;
  }
  .sky {
    position: absolute;
    inset: 0 0 auto;
    height: 34px;
    background: var(--grad);
    opacity: 0.22;
    mask: linear-gradient(#000, transparent);
  }
  .line {
    width: 62%;
    height: 6px;
    border-radius: 3px;
    background: var(--ink);
  }
  .cards {
    display: grid !important;
    grid-template-columns: 1.4fr 1fr;
    gap: 6px;
  }
  .cards > i {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 34px;
    padding: 6px;
    box-sizing: border-box;
    border-radius: 6px;
    background: var(--surface);
  }
  .grad {
    width: 100%;
    height: 4px;
    border-radius: 2px;
    background: var(--grad);
  }
  .col {
    flex: 1;
    border-radius: 1.5px;
    background: var(--viz);
  }
  .h1 {
    height: 40%;
  }
  .h2 {
    height: 75%;
  }
  .h3 {
    height: 100%;
  }
  .link {
    width: 34%;
    height: 4px;
    border-radius: 2px;
    background: var(--link);
  }
  .two {
    display: flex;
    flex-wrap: wrap;
    gap: 8px var(--s8);
  }
  .two .pline0 {
    gap: 12px;
  }
</style>
