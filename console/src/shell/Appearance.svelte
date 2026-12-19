<script lang="ts">
  // Appearance (E-552): how the console looks, for the person, in this
  // browser. Three choices first (light or dark, how lively, which look),
  // every knob of the look one click deeper. Each change shows at once on
  // the console behind the panel; there is nothing to save.
  import { dialog } from "../ds/dialog";
  import Icon from "../ds/Icon.svelte";
  import type { IconName } from "../ds/icons";
  import { derive } from "../lib/theme/derive";
  import { applyPreset, DEFAULT_PRESET, FONTS, GROUPS, LEVELS, PRESETS, type Knob } from "../lib/theme/knobs";
  import { loadFont } from "../lib/theme/fonts";
  import { theme, type Mode } from "../lib/theme/theme.svelte";

  let { onclose }: { onclose: () => void } = $props();

  const modes: [Mode, string, IconName][] = [["dark", "Dark", "moon"], ["light", "Light", "sun"], ["system", "Like my device", "desktop"]];
  let fine = $state(false);
  let pasting = $state(false);
  let pasted = $state("");
  let said = $state("");
  let failed = $state("");
  let raw = $state(false);

  const previews = $derived(Object.keys(PRESETS).map((name) => ({ name, vars: derive(applyPreset(name, theme.knobs), theme.dark).vars })));
  const hard = $derived(theme.checks.filter((c) => c.ratio < c.needs));
  const style = (vars: Record<string, string>) => Object.entries(vars).map(([k, v]) => `${k}:${v}`).join(";");

  const value = (k: Knob) => theme.knobs[k.key];
  const shown = (k: Knob, v: number | string) => ("unit" in k && k.unit ? `${String(+(+v).toFixed(3)).replace(/^0\./, ".")}${k.unit}` : String(+(+v).toFixed(3)));

  async function copy() {
    failed = "";
    try {
      await navigator.clipboard.writeText(theme.export());
      said = "Copied. Send it to someone, they paste it here.";
    } catch {
      raw = true;
      failed = "This browser did not let me copy. Here is the look: select it and copy it yourself.";
    }
  }
  function paste() {
    failed = "";
    try {
      theme.import(pasted);
      said = "Done: that look is yours now.";
      pasting = false;
      pasted = "";
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && onclose()} />

<div class="panel" role="dialog" aria-label="Appearance" tabindex="-1" use:dialog>
  <header>
    <h2>Appearance</h2>
    <button class="x" aria-label="Close" onclick={onclose}><Icon name="x" size={14} /></button>
  </header>
  <p class="intro">Changes show at once and stay in this browser.</p>

  <section>
    <h3>Light or dark</h3>
    <div class="modes" role="radiogroup" aria-label="Light or dark">
      {#each modes as [m, label, icon] (m)}
        <button role="radio" aria-checked={theme.mode === m} class:on={theme.mode === m} onclick={() => theme.setMode(m)}><Icon name={icon} size={18} />{label}</button>
      {/each}
    </div>
  </section>

  <section>
    <h3>How lively</h3>
    <div class="levels" role="radiogroup" aria-label="How lively">
      {#each LEVELS as l (l.level)}
        <button role="radio" aria-checked={theme.level === l.level} class:on={theme.level === l.level} onclick={() => theme.setLevel(l.level)}>
          <span class="glow" style="--k:{[0, 0.5, 1][l.level]}" aria-hidden="true"></span>
          <b>{l.name}</b><small>{l.says}</small>
        </button>
      {/each}
    </div>
  </section>

  <section>
    <h3>Look</h3>
    <div class="looks" role="radiogroup" aria-label="Look">
      {#each previews as p (p.name)}
        <button role="radio" aria-checked={theme.preset === p.name} class:on={theme.preset === p.name} onclick={() => theme.pick(p.name)}>
          <span class="mini" style={style(p.vars)} aria-hidden="true">
            <i class="bar"></i><i class="page"><i class="card"><i class="line"></i><i class="grad"></i></i><i class="link"></i></i>
          </span>
          <b>{p.name}</b><small>{PRESETS[p.name]!.says}</small>
        </button>
      {/each}
    </div>
    {#if !theme.preset}<p class="own"><Icon name="sliders" size={14} />Your own look. Pick one above to start over from it.</p>{/if}
  </section>

  <section>
    <button class="more" aria-expanded={fine} onclick={() => (fine = !fine)}>
      <span><b>Fine-tune</b><small>Colors, gradient, type and shape, knob by knob</small></span><span class="caret" class:up={fine}><Icon name="caret" size={14} /></span>
    </button>
    {#if fine}
      <p class="checks" class:bad={hard.length}>
        {#if hard.length}<Icon name="warn" size={14} />{hard.length === 1 ? "One pair is" : `${hard.length} pairs are`} hard to read:
          {hard.map((c) => `${c.what.toLowerCase()} (${c.ratio.toFixed(1)}:1, needs ${c.needs})`).join(", ")}.
        {:else}<Icon name="check" size={14} />All text stays readable (WCAG contrast).{/if}
      </p>
      {#each GROUPS as g (g.name)}
        <details>
          <summary>{g.name}</summary>
          <div class="knobs">
            {#each g.knobs as k (k.key)}
              {#if "fonts" in k}
                <div class="knob"><span class="lbl">{k.label}</span>
                  <div class="fonts">
                    {#each FONTS as f (f)}
                      <button class:on={value(k) === f} style="font-family:'{f} Variable','{f}',system-ui" onpointerenter={() => loadFont(f)} onfocus={() => loadFont(f)} onclick={() => theme.set(k.key, f)}>{f}</button>
                    {/each}
                  </div>
                </div>
              {:else if "options" in k}
                <div class="knob"><span class="lbl">{k.label}</span>
                  <div class="seg" role="radiogroup" aria-label={k.label}>
                    {#each k.options as [v, t] (v)}
                      <button role="radio" aria-checked={String(value(k)) === String(v)} class:on={String(value(k)) === String(v)} onclick={() => theme.set(k.key, v)}>{t}</button>
                    {/each}
                  </div>
                </div>
              {:else}
                <label class="knob">
                  <span class="lbl">{k.label}</span><output>{shown(k, value(k)!)}</output>
                  <input type="range" class:hue={k.hue} min={k.min} max={k.max} step={k.step} value={value(k)} oninput={(e) => theme.set(k.key, +e.currentTarget.value)} />
                </label>
              {/if}
            {/each}
          </div>
        </details>
      {/each}
    {/if}
  </section>

  <footer>
    <button class="b" onclick={() => (theme.reset(), (said = "Back to the default: Eigen, lively, dark."))}><Icon name="reset" />Reset</button>
    <button class="b" onclick={copy}><Icon name="copy" />Copy look</button>
    <button class="b" aria-expanded={pasting} onclick={() => (pasting = !pasting)}>Paste a look</button>
  </footer>
  {#if pasting}
    <form class="paste" onsubmit={(e) => (e.preventDefault(), paste())}>
      <textarea bind:value={pasted} rows="4" placeholder="Paste the text someone copied with Copy look" aria-label="A look to take"></textarea>
      <button class="b p" disabled={!pasted.trim()}>Take this look</button>
    </form>
  {/if}
  {#if raw}<textarea class="raw" readonly rows="6" aria-label="This look as text" value={theme.export()}></textarea>{/if}
  <p class="said" role="status">{#if failed}<span class="fail">{failed}</span>{:else}{said}{/if}</p>
  <p class="base">Default: {DEFAULT_PRESET}, Lively, Dark.</p>
</div>

<style>
  .panel {
    outline: 0;
    position: fixed;
    z-index: 65;
    top: var(--s3);
    right: var(--s3);
    bottom: var(--s3);
    width: min(400px, calc(100vw - 2 * var(--s3)));
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: var(--s5);
    border-radius: var(--r-screen);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg), 0 0 0 1px var(--hl);
    animation: sheetin 0.3s var(--ease) both;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  h2 {
    margin: 0;
    font-size: var(--t-title);
    font-weight: var(--fw-h);
    letter-spacing: var(--tr-t);
  }
  .x {
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--surface);
  }
  .x:hover {
    background: var(--ink);
    color: var(--bg-page);
  }
  .intro {
    margin: 4px 0 0;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  section {
    margin-top: var(--s5);
  }
  h3 {
    margin: 0 0 var(--s2);
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--t2);
  }
  button {
    border: 0;
    background: none;
    text-align: left;
  }
  .modes {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
  }
  .modes button {
    display: grid;
    justify-items: center;
    gap: 6px;
    padding: 12px 6px;
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-cap);
    font-weight: 500;
    text-align: center;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .levels {
    display: grid;
    gap: 6px;
  }
  .levels button,
  .looks button {
    display: grid;
    gap: 2px 12px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px transparent;
    transition: box-shadow var(--d1) var(--ease), background var(--d1) var(--ease);
  }
  .levels button {
    grid-template-columns: 40px minmax(0, 1fr);
    align-items: center;
  }
  .levels .glow {
    grid-row: span 2;
    width: 40px;
    height: 40px;
    border-radius: var(--r-sm);
    background:
      radial-gradient(circle at 30% 30%, color-mix(in oklch, var(--a1) calc(var(--k) * 70%), transparent), transparent 70%),
      radial-gradient(circle at 75% 60%, color-mix(in oklch, var(--a2) calc(var(--k) * 70%), transparent), transparent 70%),
      var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    line-height: 1.35;
  }
  .modes button:hover,
  .levels button:hover,
  .looks button:hover {
    background: color-mix(in oklch, var(--ink) 6%, var(--surface));
  }
  :is(.modes, .levels, .looks) button.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .modes button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .looks {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px;
  }
  .looks button {
    align-content: start;
  }
  /* A look in small: its sidebar, its page, a card, a link and its gradient. */
  .mini {
    display: flex;
    height: 56px;
    margin-bottom: 6px;
    border-radius: var(--r-sm);
    overflow: hidden;
    background: var(--chrome);
    box-shadow: 0 0 0 1px var(--hl);
  }
  .mini i {
    display: block;
  }
  .mini .bar {
    width: 18%;
  }
  .mini .page {
    flex: 1;
    background: var(--bg-page);
    border-radius: 8px 0 0 8px;
    padding: 7px;
    display: grid;
    align-content: start;
    gap: 6px;
  }
  .mini .card {
    height: 26px;
    border-radius: 5px;
    background: var(--surface);
    padding: 6px;
    display: grid;
    gap: 5px;
  }
  .mini .line {
    width: 60%;
    height: 4px;
    border-radius: 2px;
    background: var(--ink);
  }
  .mini .grad {
    width: 80%;
    height: 3px;
    border-radius: 2px;
    background: var(--grad);
  }
  .mini .link {
    width: 34%;
    height: 4px;
    border-radius: 2px;
    background: var(--link);
  }
  .own,
  .checks {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: var(--s2) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .checks {
    align-items: flex-start;
    margin: var(--s3) 0 var(--s2);
  }
  .checks :global(svg) {
    margin-top: 1px;
    color: var(--ok);
  }
  .checks.bad {
    color: var(--ink);
  }
  .checks.bad :global(svg) {
    color: var(--warn-ink);
  }
  .more {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--surface);
  }
  .more span:first-child {
    display: grid;
    gap: 2px;
  }
  .caret {
    transition: transform var(--d2) var(--ease);
  }
  .caret.up {
    transform: rotate(180deg);
  }
  details {
    border-top: 1px solid var(--hl);
  }
  summary {
    padding: 12px 4px;
    font-size: var(--t-sm);
    font-weight: 600;
    cursor: pointer;
  }
  .knobs {
    display: grid;
    gap: 12px;
    padding: 0 4px 16px;
  }
  .knob {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 4px 12px;
    align-items: center;
    font-size: var(--t-cap);
  }
  .lbl {
    color: var(--t2);
  }
  output {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  input[type="range"] {
    grid-column: 1 / -1;
    width: 100%;
    accent-color: var(--ink);
  }
  input.hue {
    appearance: none;
    height: 8px;
    border-radius: var(--r-pill);
    background: linear-gradient(90deg in oklch longer hue, oklch(0.65 0.16 0), oklch(0.65 0.16 0));
  }
  input.hue::-webkit-slider-thumb {
    appearance: none;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--bg-page);
    box-shadow: 0 0 0 2px var(--ink);
  }
  input.hue::-moz-range-thumb {
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--bg-page);
    border: 2px solid var(--ink);
  }
  .seg,
  .fonts {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .seg button,
  .fonts button {
    min-height: 30px;
    padding: 4px 12px;
    border-radius: var(--r-pill);
    background: var(--surface);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .seg button.on,
  .fonts button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  footer {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s5);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .paste {
    display: grid;
    gap: 8px;
    margin-top: var(--s3);
  }
  textarea {
    width: 100%;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--surface);
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: var(--t-cap);
    resize: vertical;
  }
  .paste .b {
    justify-self: start;
  }
  .said {
    min-height: 1.4em;
    margin: var(--s2) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fail {
    color: var(--bad);
  }
  .base {
    margin: 2px 0 0;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  @media (max-width: 720px) {
    .panel {
      top: auto;
      left: var(--s2);
      right: var(--s2);
      bottom: var(--s2);
      width: auto;
      max-height: 78vh;
      border-radius: var(--r-screen) var(--r-screen) var(--r-lg) var(--r-lg);
    }
  }
</style>
