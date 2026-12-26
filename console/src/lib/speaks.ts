// Which of an app's containers has its log.
import type { Container, Pod } from "./container";

// What the platform puts beside an app: it says nothing about the app.
const OURS = new Set(["network-gate", "localhost-bridge"]);
/** The container whose log answers "what does the app say": its own, never a helper of ours or a step before its start that is over. */
export function speaks(pods: Pod[], app: string): { pod: Pod; c: Container } | undefined {
  const all = pods.flatMap((pod) => pod.containers.filter((c) => !OURS.has(c.name)).map((c) => ({ pod, c })));
  const lasts = all.filter(({ c }) => c.state !== "terminated" || c.reason !== "Completed");
  return [lasts, all].flatMap((from) => [from.find(({ c }) => c.name === "app"), from.find(({ c }) => c.name === app), from[0]]).find((x) => x);
}
