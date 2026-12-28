// What one does with an app as a whole.
import RemoveIcon from "phosphor-svelte/lib/ArchiveIcon";
import RestartIcon from "phosphor-svelte/lib/ArrowClockwiseIcon";
import BackupIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
import PauseIcon from "phosphor-svelte/lib/PauseIcon";
import StartIcon from "phosphor-svelte/lib/PlayIcon";
import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
import { backedUp, carry, make, said, send } from "$lib/api/write";
import type { App } from "$lib/say";
import type { Deed } from "../../parts/More.svelte";
import { ask } from "../../shell/asked.svelte";
import { go, router } from "../../shell/router.svelte";

export const patch = (a: App, patch: Record<string, unknown>, reason?: string) => make(() => send("patch", "/v0/apps/{name}", { at: { name: a.name }, body: { patch, reason } }));
export const start = (a: App) => patch(a, { paused: false });
/** The platform keeps backups of what the company runs; a paused app was backed up as it stopped. */
export const backsUp = (a: App) => !a.owner && !a.copyOf && !a.paused;
export const backUp = (a: App) => make(async () => backedUp([await send("post", "/v0/apps/{name}/backups", { at: { name: a.name } })]));

const remove = async (a: App, deleteData: boolean) => {
  await carry(() => said(send("delete", "/v0/apps/{name}", { at: { name: a.name }, query: { deleteData, reason: "removed from the console" } })));
  go(router.path);
};

export function deeds(a: App, name: string): Deed[] {
  const lone = !!a.owner || !!a.copyOf;
  return [
    ...(a.paused
      ? [{ label: "Start", icon: StartIcon, does: () => start(a) }]
      : [
          {
            label: "Restart",
            icon: RestartIcon,
            does: (at: HTMLElement) =>
              ask(at, { title: `Restart ${name}?`, text: "It is away for a moment. Its data and settings stay.", yes: "Restart", does: () => carry(() => send("post", "/v0/apps/{name}/restart", { at: { name: a.name }, body: { reason: "restarted from the console" } })) }),
          },
          ...(lone
            ? []
            : [
                {
                  label: "Pause",
                  icon: PauseIcon,
                  does: (at: HTMLElement) =>
                    ask(at, { title: `Pause ${name}?`, text: "Nobody can open it until you start it again. Its data and settings stay.", yes: "Pause", does: () => carry(() => send("patch", "/v0/apps/{name}", { at: { name: a.name }, body: { patch: { paused: true } } })) }),
                },
              ]),
        ]),
    ...(backsUp(a) ? [{ label: "Back up now", icon: BackupIcon, does: () => backUp(a) }] : []),
    ...(lone ? [] : [{ label: "Remove, keep its data", icon: RemoveIcon, bad: true, does: (at: HTMLElement) => ask(at, { title: `Remove ${name}?`, text: "Nobody can open it any more. Its data stays under Removed: when you install it again, it finds it there.", yes: "Remove", bad: true, does: () => remove(a, false) }) }]),
    { label: "Remove with its data", icon: DeleteIcon, bad: true, does: (at: HTMLElement) => ask(at, { title: `Remove ${name} and delete its data?`, text: "Everything in it goes for good. That cannot be undone.", yes: "Delete for good", bad: true, does: () => remove(a, true) }) },
  ];
}
