<script lang="ts">
  import LastIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
  import SystemIcon from "phosphor-svelte/lib/DesktopIcon";
  import NormalIcon from "phosphor-svelte/lib/GridFourIcon";
  import SmallIcon from "phosphor-svelte/lib/GridNineIcon";
  import DarkIcon from "phosphor-svelte/lib/MoonIcon";
  import ColorIcon from "phosphor-svelte/lib/PaintBucketIcon";
  import RowsIcon from "phosphor-svelte/lib/RowsIcon";
  import OpenIcon from "phosphor-svelte/lib/SidebarIcon";
  import FoldedIcon from "phosphor-svelte/lib/SidebarSimpleIcon";
  import LargeIcon from "phosphor-svelte/lib/SquareIcon";
  import LightIcon from "phosphor-svelte/lib/SunIcon";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import Value from "../parts/Value.svelte";
  import { color, lists, motion, theme, tiles } from "../shell/look.svelte";
  import Flight from "./Flight.svelte";
  import Row from "./Row.svelte";

  const bar = Sidebar.useSidebar();
</script>

<Row label="Your color">
  <Value
    label="Your color"
    bind:value={color.value}
    options={[
      { value: "green", label: "Green", icon: ColorIcon, ink: "text-(--own-green)" },
      { value: "blue", label: "Blue", icon: ColorIcon, ink: "text-(--own-blue)" },
      { value: "yellow", label: "Yellow", icon: ColorIcon, ink: "text-(--own-yellow)" },
      { value: "red", label: "Red", icon: ColorIcon, ink: "text-(--own-red)" },
      { value: "violet", label: "Violet", icon: ColorIcon, ink: "text-(--own-violet)" },
    ]}
  />
</Row>
<Row label="Light or dark">
  <Value label="Light or dark" bind:value={theme.value} standard={theme.standard} options={[{ value: "light", label: "Light", icon: LightIcon }, { value: "system", label: "System", icon: SystemIcon }, { value: "dark", label: "Dark", icon: DarkIcon }]} />
</Row>
<Row label="Side bar">
  <Value label="Side bar" bind:value={() => (bar.open ? "open" : "folded"), (v) => bar.setOpen(v === "open")} standard="open" options={[{ value: "folded", label: "Folded", icon: FoldedIcon }, { value: "open", label: "Open", icon: OpenIcon }]} />
</Row>
<Row label="Show apps as">
  <Value label="Show apps as" bind:value={lists.value} standard={lists.standard} options={[{ value: "last", label: "As last time", icon: LastIcon }, { value: "tiles", label: "Tiles", icon: NormalIcon }, { value: "rows", label: "Rows", icon: RowsIcon }]} />
</Row>
<Row label="Tile size">
  <Value label="Tile size" bind:value={tiles.value} standard={tiles.standard} options={[{ value: "small", label: "Small", icon: SmallIcon }, { value: "normal", label: "Normal", icon: NormalIcon }, { value: "large", label: "Large", icon: LargeIcon }]} />
</Row>
<Row label="Animation in ms">
  <Value label="Animation in ms" bind:value={motion.value} standard={motion.standard} options={motion.all.map((v) => ({ value: v, label: v }))} />
  {#snippet sample()}<Flight />{/snippet}
</Row>
