// Copying, in one place: the word on the button changes for whoever looks at
// it, and is said to whoever listens (WCAG 4.1.3).
import { say } from "@cell/ui/keyboard";

/** Copies the text and says so. Throws when the browser does not allow it; the place says what to do instead. */
export async function toClipboard(text: string) {
  try {
    await navigator.clipboard.writeText(text);
  } catch (e) {
    say("Your browser did not let me copy it. Select the text instead.");
    throw e;
  }
  say("Copied.");
}
