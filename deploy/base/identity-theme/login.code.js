// The six-digit code (E-586): one ordinary field, so the keyboard and every
// password manager know it, and the digits drawn in six places over it.
// Without this script the field is simply a field.
const field = document.querySelector(".code input"), box = field.parentElement, form = field.form;
const places = Array.from({ length: 6 }, () => box.appendChild(document.createElement("i")));
for (const p of places) p.ariaHidden = "true";
box.classList.add("on");
document.querySelector("#otp-goes")?.removeAttribute("hidden");

function draw() {
  const has = document.activeElement === field, a = Math.min(field.selectionStart, 5), b = field.selectionEnd;
  places.forEach((p, i) => {
    p.textContent = field.value[i] ?? "";
    p.className = has && b > field.selectionStart && i >= a && i < b ? "picked" : has && i === a && b === field.selectionStart && !p.textContent ? "next" : "";
  });
}
field.addEventListener("input", () => {
  // Pasted as "123 456" it is the same code.
  const code = field.value.replace(/\D/g, "").slice(0, 6);
  if (code !== field.value) field.value = code;
  draw();
  // Six digits are a whole code: no need to press anything. The page says so
  // beforehand (E-1090).
  if (field.id === "otp" && code.length === 6) form.requestSubmit();
});
document.addEventListener("selectionchange", draw);
for (const on of ["focus", "blur", "select", "keyup"]) field.addEventListener(on, draw);
addEventListener("pageshow", draw);
form.addEventListener("submit", (e) => {
  // The sixth digit already sent the code. Enter right after it must not send
  // the empty field of the page that came back: it would count as one more
  // wrong code and lock the account for a while.
  if (field.id !== "otp" || field.value) return;
  e.preventDefault();
  for (const b of form.querySelectorAll("[type=submit]")) b.disabled = false;
});
// On a phone the person taps the field: one that already has the focus gets
// no suggestion from the password manager there.
if (field.id === "otp" && !matchMedia("(pointer: coarse)").matches) field.focus();
draw();
