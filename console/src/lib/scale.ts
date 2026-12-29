// Drawing sizes as they are (E-1760): one scale for all the stores of a
// picture. Area is amount, so 40 GB beside 10 GB is four times as large; the
// smallest still has to be seen, so below that it is drawn at the least.
export type Drawn = { w: number; h: number; /** Too small for the scale: drawn larger than it is. */ least: boolean };

const GB = 2 ** 30, MB = 2 ** 20;
/** The bytes one square of the scale stands for: a round number, the largest store some 20 to 50 of them. */
export function square(top: number): number {
  const want = top / 50;
  if (want <= GB) {
    let n = GB;
    while (n / 2 >= want && n > MB) n /= 2;
    return n;
  }
  for (let p = 1; ; p *= 10) for (const s of [1, 2, 5]) if (s * p * GB >= want) return s * p * GB;
}

/** Each size as drawn, the largest as wide and high as given. */
export function toScale(sizes: number[], w: number, h: number, least = 16): Drawn[] {
  const top = Math.max(...sizes, 0);
  return sizes.map((s) => {
    const k = top > 0 ? Math.sqrt(Math.max(0, s) / top) : 0, small = k * h < least;
    return small ? { w: (least * w) / h, h: least, least: true } : { w: Math.round(k * w), h: Math.round(k * h), least: false };
  });
}
/** One square of the scale as drawn, in pixels. */
export const side = (unit: number, top: number, w: number, h: number) => (top > 0 ? Math.sqrt((unit / top) * w * h) : 0);
