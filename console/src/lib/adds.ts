import { say } from "@cell/ui/keyboard";

/**
 * Svelte action for a <select> that adds what is picked, such as "+ Person".
 * On a closed list the arrows and letters pick at once on Windows and Linux,
 * so whoever has no mouse would add the first one on the way to the third:
 * here such a key opens the list, and only what is picked in it is added. The
 * list looks the same afterwards, so what came is said.
 */
export function adds(list: HTMLSelectElement, add: (value: string) => void) {
  const open = (e: KeyboardEvent) => {
    if (e.altKey || e.ctrlKey || e.metaKey || e.key === " " || !(e.key.length === 1 || /^(Arrow|Page|Home|End)/.test(e.key)) || !("showPicker" in list)) return;
    e.preventDefault();
    list.showPicker();
  };
  const picked = () => {
    const { value, label } = list.selectedOptions[0]!;
    list.value = "";
    if (!value) return;
    add(value);
    say(`${label} added.`);
  };
  list.addEventListener("keydown", open);
  list.addEventListener("change", picked);
  return { update: (next: (value: string) => void) => void (add = next) };
}
