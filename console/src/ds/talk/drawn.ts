// What a conversation needs once something was said in it: the answer with
// its evidence, and the agent's steps in words. By far the most of it, and a
// page opens with an empty box: it comes when someone goes to the box
// (Talk.svelte), or while nothing else happens (App.svelte) (E-1231).
import { trail } from "../../lib/looking";
import Advice from "./Advice.svelte";
import Answer from "./Answer.svelte";
import Changed from "./Changed.svelte";

export default { Advice, Answer, Changed, trail };
