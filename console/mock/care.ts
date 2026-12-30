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
    : [...nodes, { ...nodes[0]!, name: "m5", role: "agent", system: false, ready: true, planned: undefined, site: undefined, trusted: undefined, address: "10.0.0.15", address6: undefined, apps: [], parts: [], calls: [], cpuUsed: 0.2, memoryUsed: 1.1 * 2 ** 30, diskUsed: 6 * 2 ** 30, since: new Date(joinedAt).toISOString(), joined: new Date(joinedAt).toISOString() }];

// One more machine from the host (E-660): bought eight seconds after the
// link was made, then set up, then in the cell.
type Bookings = components["schemas"]["Bookings"];
type Booking = components["schemas"]["Booking"];
const sold = { memory: 16 * 2 ** 30, cpu: 4, disk: 240 * 2 ** 30, price: 59, currency: "EUR" };
let asked: Booking | undefined;
let askedAt = 0;
export function book(by: string, why?: string): Booking {
  askedAt = Date.now();
  joinedAt = askedAt + 26_000;
  return (asked = { id: `b${askedAt}`, url: `https://hosting.example/buy?b=b${askedAt}`, expiresAt: new Date(askedAt + 86_400_000).toISOString(), by, machine: sold, why });
}
// A budget stands eight seconds after its page was asked for. It holds one
// machine: the next one is beyond it. With MOCK_HOSTED=tight one stands
// already, and all of it is in use.
let budget: Bookings["budget"] = process.env.MOCK_HOSTED === "tight" ? { limit: 59, used: 59, currency: "EUR", over: true } : undefined;
let budgetAt = 0;
export function askBudget(by: string): Booking {
  budgetAt = Date.now();
  return { id: `g${budgetAt}`, url: `https://hosting.example/buy?b=g${budgetAt}`, expiresAt: new Date(budgetAt + 86_400_000).toISOString(), by, budget: true };
}
export function endBudget() {
  budget = undefined;
}
export function bookings(): Bookings {
  if (budgetAt && Date.now() > budgetAt + 8000) {
    const used = budget?.used ?? 0;
    budget = { limit: used + 59, used, currency: "EUR", over: false };
    budgetAt = 0;
  }
  const s = (Date.now() - askedAt) / 1000;
  if (!asked || s < 8) return { machines: [], asked, budget };
  const state = s < 13 ? "booked" : s < 22 ? "starting" : s < 28 ? "joining" : "joined";
  return { machines: [{ id: `m${askedAt}`, name: "m5", state, by: asked.by, since: new Date(askedAt + 8000).toISOString(), ...sold }], budget };
}
