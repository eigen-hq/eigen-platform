// One call at a time with its own outcome: what is under way, what came of
// it, and what failed with a way to try again, each under the name of the
// place that shows it.
export class Doing {
  busy = $state("");
  said = $state<Record<string, string>>({});
  tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  #after: () => unknown;
  constructor(after: () => unknown = () => {}) {
    this.#after = after;
  }
  /** Runs it; what it answers is the receipt. Answers whether it worked. */
  async act(key: string, run: () => Promise<string>): Promise<boolean> {
    this.busy = key;
    delete this.tried[key];
    try {
      this.said[key] = await run();
      await this.#after();
      return true;
    } catch (error) {
      this.tried[key] = { error, again: () => void this.act(key, run) };
      return false;
    } finally {
      this.busy = "";
    }
  }
}
