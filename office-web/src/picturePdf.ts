// A PDF of pictures, a page each: what a Hangul file's pages are given to the
// drive as, for someone who may see the file and not take it. Its words are
// in the pictures alone.
export type PicturedPage = { jpeg: Uint8Array; /** The picture's, in pixels. */ width: number; height: number; /** Pixels to a 96th of an inch, where it isn't the others'. */ scale?: number };

/** A page's sides in points, for one drawn at `scale` pixels to a 96th of an inch. */
const points = (pixels: number, scale: number) => Math.round((pixels / scale) * 75) / 100;

export function pdfOfPictures(pages: PicturedPage[], scale: number): Uint8Array<ArrayBuffer> {
  const parts: Uint8Array[] = [];
  const starts: number[] = [];
  let length = 0;
  const put = (part: string | Uint8Array) => {
    const bytes = typeof part === "string" ? new TextEncoder().encode(part) : part;
    parts.push(bytes);
    length += bytes.length;
  };
  const object = (number: number, head: string, stream?: string | Uint8Array) => {
    starts[number] = length;
    put(`${number} 0 obj\n${head}\n`);
    if (stream !== undefined) {
      put("stream\n");
      put(stream);
      put("\nendstream\n");
    }
    put("endobj\n");
  };
  // Three objects a page after the first two: the page, what it draws, the picture.
  const first = (at: number) => 3 + at * 3;
  put("%PDF-1.7\n%âã\n");
  object(1, "<< /Type /Catalog /Pages 2 0 R >>");
  object(2, `<< /Type /Pages /Count ${pages.length} /Kids [${pages.map((_, at) => `${first(at)} 0 R`).join(" ")}] >>`);
  pages.forEach(({ jpeg, width, height, scale: own = scale }, at) => {
    const number = first(at);
    const [across, down] = [points(width, own), points(height, own)];
    const drawn = `q ${across} 0 0 ${down} 0 0 cm /P Do Q`;
    object(number, `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${across} ${down}] /Contents ${number + 1} 0 R /Resources << /XObject << /P ${number + 2} 0 R >> >> >>`);
    object(number + 1, `<< /Length ${drawn.length} >>`, drawn);
    object(number + 2, `<< /Type /XObject /Subtype /Image /Width ${width} /Height ${height} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${jpeg.length} >>`, jpeg);
  });
  const table = length;
  const count = 3 + pages.length * 3;
  put(`xref\n0 ${count}\n0000000000 65535 f \n`);
  for (let number = 1; number < count; number += 1) put(`${String(starts[number]).padStart(10, "0")} 00000 n \n`);
  put(`trailer\n<< /Size ${count} /Root 1 0 R >>\nstartxref\n${table}\n%%EOF\n`);
  const whole = new Uint8Array(length);
  let at = 0;
  for (const part of parts) {
    whole.set(part, at);
    at += part.length;
  }
  return whole;
}
