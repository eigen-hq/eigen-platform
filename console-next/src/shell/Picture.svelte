<script lang="ts">
  // A picture as Eigen Office draws one: at its foot it does not fade to white but
  // turns light by its own colours: it gives way early to a blurred, brighter copy
  // of itself, which then runs into the ground.
  let { urls, ink }: { /** In the light and in the dark, or one of their own for both. */ urls: string[]; ink?: "light" | "dark" } = $props();
</script>

<div class="layer" data-ink={ink}>
  {#each urls as url, i (url)}
    <div class={["layer", urls.length > 1 && ["ours", i ? "opacity-0 dark:opacity-100" : "dark:opacity-0"]]}>
      <img src={url} alt="" draggable="false" class="glow" />
      <img src={url} alt="" draggable="false" class="picture" />
    </div>
  {/each}
</div>

<style>
  .layer {
    position: absolute;
    inset: 0;
  }
  .ours {
    transition: opacity var(--motion-ms) cubic-bezier(0.4, 0, 0.2, 1);
  }
  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    mask-repeat: no-repeat;
  }
  /* Ours have what they are about in the upper half. */
  .ours img {
    object-position: 50% 25%;
  }
  .picture {
    mask-image: linear-gradient(to bottom, #000 20%, rgb(0 0 0 / 0.9) 30%, rgb(0 0 0 / 0.7) 40%, rgb(0 0 0 / 0.45) 50%, rgb(0 0 0 / 0.22) 60%, rgb(0 0 0 / 0.07) 70%, transparent 80%);
  }
  .glow {
    scale: 1.1;
    filter: blur(40px) brightness(1.25) saturate(1.5);
    mask-image: linear-gradient(to bottom, #000 45%, rgb(0 0 0 / 0.9) 54%, rgb(0 0 0 / 0.7) 64%, rgb(0 0 0 / 0.45) 73%, rgb(0 0 0 / 0.22) 82%, rgb(0 0 0 / 0.07) 91%, transparent 100%);
  }
  /* One of their own that the title cannot be read on, a dark one by light or a bright one in the
     dark: it has run out where the title begins. */
  :global(:root:not(.dark)) [data-ink="light"] img,
  :global(:root.dark) [data-ink="dark"] img {
    mask-image: linear-gradient(to bottom, #000 22%, rgb(0 0 0 / 0.9) 27%, rgb(0 0 0 / 0.7) 32%, rgb(0 0 0 / 0.45) 37%, rgb(0 0 0 / 0.22) 42%, rgb(0 0 0 / 0.07) 47%, transparent 52%);
  }
  :global(.dark) .glow {
    filter: blur(40px) brightness(0.75) saturate(1.5);
  }
</style>
