<script lang="ts">
  // What somebody wrote about something: as high as its words, at most as the pictures
  // over it (`Pictures`); what is longer scrolls in there and fades at its end.
  let { text }: { text: string } = $props();
  let box = $state<HTMLElement>();
  let before = $state(false), after = $state(false);
  const look = () => {
    if (!box) return;
    before = box.scrollTop > 1;
    after = box.scrollTop < box.scrollHeight - box.clientHeight - 1;
  };
  $effect(() => {
    void text;
    if (!box) return;
    const room = new ResizeObserver(look);
    room.observe(box);
    look();
    return () => room.disconnect();
  });
</script>

<!-- Room over the words only, so three lines of them take two rows and not three. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div bind:this={box} onscroll={look} tabindex={before || after ? 0 : undefined} class={["no-scrollbar keyed max-h-picture overflow-y-auto rounded-lg px-1 pt-1", after && "mask-b-from-[calc(100%-2rem)]"]}>
  <p class="whitespace-pre-line wrap-anywhere">{text}</p>
</div>
