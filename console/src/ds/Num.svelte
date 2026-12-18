<script lang="ts">
  // A figure that counts up once when it first shows (E-577): "20", "3.9",
  // "$42". Anything else (a time, a word, a long number) just stands there.
  import { onMount } from "svelte";
  import { moves } from "./alive";

  let { text }: { text: string } = $props();
  const parts = $derived(/^(\D{0,2})(\d{1,3})(?:([.,])(\d))?(?![\d.,:])(.*)$/s.exec(text));
  let k = $state(1);
  onMount(() => {
    if (!parts || !moves()) return;
    const start = performance.now();
    let frame = 0;
    const step = (now: number) => {
      const t = Math.min(1, (now - start) / 750);
      k = 1 - (1 - t) ** 4;
      if (t < 1) frame = requestAnimationFrame(step);
    };
    k = 0;
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  });
  const shown = $derived.by(() => {
    if (!parts || k === 1) return text;
    const [, before, whole, point, tenth, rest] = parts;
    const v = Number(`${whole}.${tenth ?? 0}`) * k;
    return `${before}${point ? v.toFixed(1).replace(".", point) : Math.round(v)}${rest}`;
  });
</script>

{shown}
