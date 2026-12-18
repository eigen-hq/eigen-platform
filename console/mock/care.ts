// What the pages of backups, machines, storage and knowledge play in
// memory beyond the cell's data: a machine that joins a little after its
// key was made.
import type { components } from "../src/lib/api/schema";

type Node = components["schemas"]["Node"];
let joinedAt = 0;
/** A join key was made: its machine comes in twelve seconds later. */
export const joins = () => (joinedAt = Date.now() + 12_000);
/** The machines, with the one that joined. */
export const machines = (nodes: Node[]): Node[] =>
  !joinedAt || Date.now() < joinedAt
    ? nodes
    : [...nodes, { ...nodes[0]!, name: "m5", role: "agent", system: false, ready: true, planned: undefined, site: undefined, trusted: undefined, address: "10.0.0.15", address6: undefined, apps: [], calls: [], cpuUsed: 0.2, memoryUsed: 1.1 * 2 ** 30, diskUsed: 6 * 2 ** 30, since: new Date(joinedAt).toISOString(), joined: new Date(joinedAt).toISOString() }];
