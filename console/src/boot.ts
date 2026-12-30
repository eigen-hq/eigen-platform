// What the console does before its code is here (E-1465). Every page that is
// loaded goes to the identity and back first (lib/api/auth.ts), so it leaves
// at once, without starting a console nobody sees. Back again, the token and
// what the page reads are asked for while the code loads.
import { finishSignIn, fresh, leaves, signIn, told } from "./lib/api/auth";
import { ahead, read } from "./lib/api/memory";
import { LANG } from "./lib/languages";

const app = () => void import("./main");

if (told() && leaves()) {
  signIn().catch(app); // the console tries it once more and says what is wrong
  setTimeout(app, 2000); // the identity takes its time: the console says so
} else {
  // Whatever fails here fails in the console too, which says it.
  finishSignIn()
    .then(async (back) => {
      const token = back && (await fresh());
      if (!token) return;
      const headers = new Headers();
      headers.set("Authorization", `Bearer ${token}`);
      // In the browser's own languages: the platform learns the person's by it (lib/api/client.ts).
      read(new Request(`${location.origin}/v0/whoami`, { headers })).catch(() => {});
      headers.set("Accept-Language", LANG);
      ahead(location.pathname, headers);
    })
    .catch(() => {});
  app();
}
// measuring check, taken back in the next commit
