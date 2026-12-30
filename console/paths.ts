// The drawings of logos, in fewer digits. They stand on a canvas of 24 and are
// shown at 70 pixels at most, so a hundredth of a unit is 0.03 pixels: nobody
// sees it, and all of them together weigh a quarter less (E-1832).
const TAKES: Record<string, number> = { m: 2, l: 2, h: 1, v: 1, c: 6, s: 4, q: 4, t: 2, a: 7, z: 0 };
const NUMBER = /[-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?/iy;
const round = (n: number, to = 100) => Math.round(n * to) / to;

/** A path's d with two digits, every step counted from where the pen really stands, so no error adds up. */
export function fewerDigits(d: string): string {
  let i = 0, out = "", last = "";
  // Where the pen is in the original, where it is in ours, and where both began.
  let x = 0, y = 0, X = 0, Y = 0, from = [0, 0, 0, 0];
  const skip = () => {
    while (/[\s,]/.test(d[i] ?? "")) i++;
  };
  // An arc's two flags are one character each and may stand without a space.
  const read = (flag: boolean) => {
    skip();
    if (flag) return Number(d[i++]);
    NUMBER.lastIndex = i;
    const m = NUMBER.exec(d);
    if (!m) throw new Error(`no number in a path at ${d.slice(i, i + 20)}`);
    i = NUMBER.lastIndex;
    return Number(m[0]);
  };
  for (skip(); i < d.length; skip()) {
    const c = d[i++]!, k = c.toLowerCase(), near = c === k;
    if (TAKES[k] === undefined) throw new Error(`a path has no command ${c}`);
    if (k === "z") {
      out += last = "z";
      [x, y, X, Y] = from as [number, number, number, number];
      continue;
    }
    let first = true;
    do {
      const a = Array.from({ length: TAKES[k]! }, (_, j) => read(k === "a" && (j === 3 || j === 4)));
      const o: number[] = [];
      if (k === "h") {
        x = a[0]! + (near ? x : 0);
        X += o[0] = round(x - X);
      } else if (k === "v") {
        y = a[0]! + (near ? y : 0);
        Y += o[0] = round(y - Y);
      } else {
        const start = k === "a" ? 5 : 0, bx = near ? x : 0, by = near ? y : 0;
        for (let j = 0; j < start; j++) o.push(round(a[j]!, 10000));
        // Where an arc's circle lies hangs on the step between its two ends, most of all in a full or half circle: that step stays as it is.
        for (let j = start; j < a.length; j += 2) o.push(...(k === "a" ? [round(bx + a[j]! - x, 10000), round(by + a[j + 1]! - y, 10000)] : [round(bx + a[j]! - X), round(by + a[j + 1]! - Y)]));
        [x, y] = [bx + a.at(-2)!, by + a.at(-1)!];
        X += o.at(-2)!;
        Y += o.at(-1)!;
      }
      const name = k === "m" && !first ? "l" : k;
      if (name === "m") from = [x, y, X, Y];
      let s = name === last || (last === "m" && name === "l") ? "" : name;
      if (name === "m") s = "m";
      for (const n of o) {
        const t = String(n).replace(/^(-?)0\./, "$1.");
        // A second point begins the next number by itself.
        s += (s === name || t.startsWith("-") || (t.startsWith(".") && /\.\d+$/.test(s || out)) ? "" : " ") + t;
      }
      out += s;
      last = name;
      first = false;
      skip();
    } while (/[-+.\d]/.test(d[i] ?? ""));
  }
  return out;
}

/** Of a whole drawing only its path, which is all the console draws. */
export const lighter = (svg: string): string => ` d="${fewerDigits(/ d="([^"]+)"/.exec(svg)![1]!)}"`;
