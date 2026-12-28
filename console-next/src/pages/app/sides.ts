// The sides an app is looked at from, and all of them together.
import BackupsIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
import DataIcon from "phosphor-svelte/lib/DatabaseIcon";
import AboutIcon from "phosphor-svelte/lib/InfoIcon";
import ActivityIcon from "phosphor-svelte/lib/PulseIcon";
import type { components } from "$lib/api/schema";
import type { App } from "$lib/say";

type Backup = components["schemas"]["Backup"];
export const sides = (of: App[], backups: Backup[] | undefined, happened: number) => [
  { id: "about", label: "Overview", icon: AboutIcon },
  { id: "data", label: "Data", icon: DataIcon },
  { id: "backups", label: "Backups", icon: BackupsIcon, count: (backups ?? []).filter((b) => b.phase === "Completed" && of.some((a) => a.name === b.app)).length },
  { id: "activity", label: "Activity", icon: ActivityIcon, count: happened },
];
