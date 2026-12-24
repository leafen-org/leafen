// A large file's bytes read as they come, with how many have so far: what a page says while it waits for them (the
// office's and the drive's screens, and the mark that an editor comes).

/** Bytes come of how many there are; `there` is 0 where the server doesn't say. */
export type Come = { come: number; there: number };

/**
 * What comes is told of once what is left would take a while yet at the pace of the last half second: what a browser
 * reads from its own copy, or a near server sends, comes in a moment and is said nothing of. One of no said size is told
 * of once it has come a second.
 */
const PACE_MS = 500;
const LEFT_LONG_MS = 1_500;
const UNTOLD_AFTER_MS = 1_000;

/** How long nothing may come before a page says the line stopped. */
export const STALLED_MS = 8_000;

/** Weighs one thing's coming, told each time more of it has: whether it is worth telling of, and once it is, still. */
export function longComing(): (come: number, there: number) => boolean {
  let long = false;
  let began = -1;
  let last = { at: 0, come: 0 };
  return (come, there) => {
    if (long) return true;
    const now = performance.now();
    if (began < 0) (began = now, last = { at: now, come });
    const took = now - last.at;
    if (there ? took < PACE_MS : now - began < UNTOLD_AFTER_MS) return false;
    const pace = come - last.come;
    last = { at: now, come };
    return (long = !there || (come < there && (there - come) * took >= LEFT_LONG_MS * pace));
  };
}

/** The whole body of an answer, `heard` told as it comes. One that ends before the size it said failed on the way, as one the line broke. */
export async function bytesComing(answer: Response, heard: (come: number, there: number) => void): Promise<Uint8Array<ArrayBuffer>> {
  const reader = answer.body?.getReader();
  if (!reader) return new Uint8Array(await answer.arrayBuffer());
  // Packed for the way, the size said is not the file's.
  const there = answer.headers.has("Content-Encoding") ? 0 : Number(answer.headers.get("Content-Length")) || 0;
  let bytes = new Uint8Array(there || 1 << 16);
  let come = 0;
  heard(0, there);
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    if (come + value.length > bytes.length) {
      const more = new Uint8Array(Math.max(come + value.length, bytes.length * 2));
      more.set(bytes.subarray(0, come));
      bytes = more;
    }
    bytes.set(value, come);
    come += value.length;
    heard(come, there);
  }
  if (come < there) throw new TypeError("network error: the answer broke off");
  return come === bytes.length ? bytes : bytes.slice(0, come);
}
