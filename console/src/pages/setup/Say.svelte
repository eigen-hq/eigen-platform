<script lang="ts">
  // Where someone says what their company does, in their own words. What the
  // cell understood gets a line of light under it while they type; examples
  // write themselves until they begin.
  import { moves } from "../../ds/alive";
  import { understood } from "../../lib/onboard";

  let { value = $bindable(), words, label, oninput, onenter }: { value: string; words: string[]; label: string; oninput: () => void; onenter: () => void } = $props();
  const EXAMPLES = [
    "We build timber houses with 14 people and share the plans with the site …",
    "A dental practice: two locations, one calendar, a handbook for new staff …",
    "Wir sind eine Kanzlei mit acht Leuten und sehr vielen Akten …",
    "A design agency. Everyone needs to see who does what by when …",
    "We bake bread at night and sell it in three shops …",
  ];
  const parts = $derived(understood(value, words));

  // The example types itself, rests, and gives way to the next.
  let example = $state(EXAMPLES[0]!);
  $effect(() => {
    if (value || !moves()) return;
    let i = 0, n = 0, t: ReturnType<typeof setTimeout>;
    example = "";
    const step = () => {
      const full = EXAMPLES[i]!;
      n++;
      example = full.slice(0, n);
      if (n < full.length) t = setTimeout(step, 26 + (n % 7) * 7);
      else t = setTimeout(() => ((i = (i + 1) % EXAMPLES.length), (n = 0), step()), 3200);
    };
    t = setTimeout(step, 700);
    return () => clearTimeout(t);
  });
</script>

<div class="say">
  <p class="mirror" aria-hidden="true">{#each parts as p, i (i)}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}{value ? "​" : `${example}​`}</p>
  <!-- svelte-ignore a11y_autofocus -->
  <textarea
    bind:value
    aria-label={label}
    placeholder={example}
    maxlength="2000"
    rows="1"
    autofocus
    spellcheck="false"
    {oninput}
    onkeydown={(e) => {
      if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
      e.preventDefault();
      onenter();
    }}
  ></textarea>
</div>

<style>
  /* The mirror is as tall as the text; the field lies on it, letter on letter. */
  .say {
    position: relative;
    min-height: 3.9em;
    font-size: clamp(20px, 2.1vw, 27px);
    line-height: 1.36;
    letter-spacing: var(--tr-s);
  }
  .mirror,
  textarea {
    margin: 0;
    padding: 0;
    border: 0;
    font: inherit;
    font-weight: 500;
    line-height: inherit;
    letter-spacing: inherit;
    word-spacing: 0;
    white-space: pre-wrap;
    overflow-wrap: break-word;
  }
  .mirror {
    color: transparent;
    min-height: 3.9em;
    pointer-events: none;
  }
  textarea {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    background: none;
    resize: none;
    overflow: hidden;
    outline: 0;
    caret-color: var(--g2);
  }
  /* The box around it shows the focus. */
  textarea:focus-visible {
    outline: 0;
  }
  textarea::placeholder {
    color: color-mix(in oklch, var(--mute) 72%, transparent);
  }
  mark {
    color: transparent;
    background: var(--grad) 0 100% / 100% 3px no-repeat;
    border-radius: 2px;
    animation: under 0.5s var(--ease) both;
  }
  @keyframes under {
    from {
      background-size: 0 3px;
    }
  }
  @media (max-width: 720px) {
    textarea {
      font-size: inherit !important;
    }
  }
</style>
