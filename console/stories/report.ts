import type { FullResult, Reporter, TestCase } from "@playwright/test/reporter";
import { read } from "./story.ts";

// Says at the end which stories of docs/stories.md have no test yet.
export default class Report implements Reporter {
  private told = new Set<string>();
  onTestEnd(test: TestCase) {
    this.told.add(test.title.split(" ")[0]!);
  }
  onEnd(_: FullResult) {
    const all = [...read().keys()];
    const open = all.filter((id) => !this.told.has(id));
    if (this.told.size > 5 && open.length) console.log(`\n${all.length - open.length} of ${all.length} stories ran; without a test or left out: ${open.join(", ")}`);
  }
}
