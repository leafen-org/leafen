// A sheet the server draws is a picture, its columns' letters and its rows'
// numbers in it: each is copied from it into a band that keeps its place as
// the sheet scrolls, as the heads of one drawn here do.

/** The corner of a page drawn on `from`, `pageWidth` wide, as wide and as high as asked and as large, laid over the last `over` pixels drawn before it. */
export function bandOf(from: HTMLCanvasElement, pageWidth: number, width: number, height: number, name: string, over = 0): HTMLCanvasElement {
  const ratio = from.width / pageWidth;
  const band = document.createElement("canvas");
  band.className = `pv-band ${name}`;
  band.width = Math.max(1, Math.round(width * ratio));
  band.height = Math.max(1, Math.round(height * ratio));
  band.style.width = `${width}px`;
  band.style.height = `${height}px`;
  band.style.marginBlockStart = `${-over}px`;
  band.getContext("2d")?.drawImage(from, 0, 0);
  return band;
}
