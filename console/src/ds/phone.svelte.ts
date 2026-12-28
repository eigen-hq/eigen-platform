// On a phone the agent is the main way (E-1611): its line stays at the thumb,
// and what a page shows beside its main picture is a row of "More". The same
// width as the shell's.
import { MediaQuery } from "svelte/reactivity";

export const phone = new MediaQuery("(max-width: 720px)");
