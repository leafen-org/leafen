// A file the page fetches for more than one reader, fetched once.
// rhwp's WebAssembly is read by the page's reading (read.ts), which draws a
// Hangul file's pages, and again by the editor's studio in its frame
// (hangulFrame.ts) — megabytes, asked for a moment apart. A browser that keeps
// nothing on disk, as a private window, keeps a file in memory up to a size
// only; two requests of one file at once share its one copy being written, and
// where that copy outgrows the size, the one waiting on it is cut off (Chrome's
// ERR_CACHE_WRITE_FAILURE): on a slow line the editor never came and the file
// opened to read. Where the browser can't keep it, the second came again
// besides. So while a file comes, whoever else asks for it has its bytes from
// the one request: those come so far at once, the rest as they come. And once
// it came whole the page keeps its bytes a while, for the reader that asks a
// moment after the first had all of it: such a browser keeps no file of about
// 8 MB or more (measured 2026-12-17: Chrome in a new context kept a 6.4 MB
// answer and none of 8.2 MB or more, the studio's engine among them), so the
// engine came twice at every opening there. What came cut short, the browser's
// own copy of it, looks whole here: it is let go of once it is found out
// (forgetRead), or every reader after would have it again.
import { readEngineFile } from "@leafen/shared-web/engineFiles";
import { brokeOff } from "@leafen/shared-web/wholeFiles";

type Reading = {
  /** The answer's status and headers, once there. */
  head: Promise<Response>;
  /** What has come of the file so far, for one who asks after the first parts; all of it once it came whole. */
  parts: Uint8Array[];
  /** Those who asked meanwhile, each with a stream of their own. */
  joined: Set<ReadableStreamDefaultController<Uint8Array>>;
  /** It came, or failed: whole says which. */
  over: boolean;
  whole: boolean;
};

const coming = new Map<string, Reading>();

/** How long the page keeps a file's bytes after it came whole: the studio asks within seconds of the page's reading. */
const KEPT_MS = 120_000;

/**
 * The file at `address`, fetched as the page's own: the first to ask has the
 * browser's answer itself (a module compiled from it is kept with it), anyone
 * who asks while it still comes, or a while after it came whole, an answer of
 * the same bytes.
 */
export function readOnce(address: string): Promise<Response> {
  const going = coming.get(address);
  if (going) return join(address, going);
  const answer = readEngineFile(address);
  const reading: Reading = { head: answer, parts: [], joined: new Set(), over: false, whole: false };
  const drop = () => {
    if (coming.get(address) === reading) coming.delete(address);
    reading.parts = [];
  };
  const broke = () => (brokeOff(address), done(false));
  const done = (whole: boolean) => {
    reading.over = true;
    reading.whole = whole;
    reading.joined.clear();
    if (whole) window.setTimeout(drop, KEPT_MS);
    else drop();
  };
  reading.head = answer.then((first) => {
    void follow(reading, first.clone()).then(() => done(first.ok), broke);
    return first;
  });
  void reading.head.catch(broke);
  coming.set(address, reading);
  return reading.head;
}

/** Has the files under a package's address read anew by whoever asks next: one of them was cut short, and has come whole since. */
export function forgetRead(base: string): void {
  for (const address of coming.keys()) if (new URL(address).pathname.startsWith(base)) coming.delete(address);
}

/** Reads the copy of an answer through, handing each part to those who joined. */
async function follow(reading: Reading, copy: Response): Promise<void> {
  try {
    const reader = copy.body?.getReader();
    for (let part = await reader?.read(); part && !part.done; part = await reader?.read()) {
      reading.parts.push(part.value);
      // Each a part of its own: a reader may hand its bytes on and keep none (hangulFrame.ts).
      for (const stream of reading.joined) stream.enqueue(part.value.slice());
    }
    for (const stream of reading.joined) stream.close();
  } catch (error) {
    for (const stream of reading.joined) stream.error(error);
    throw error;
  }
}

/** An answer of the bytes one request brings, for one who asked while it came or a while after. */
async function join(address: string, reading: Reading): Promise<Response> {
  const first = await reading.head;
  // It failed while this waited for its head: it is asked for again.
  if (reading.over && !reading.whole) return readOnce(address);
  let mine: ReadableStreamDefaultController<Uint8Array> | null = null;
  const body = new ReadableStream<Uint8Array>({
    start(stream) {
      mine = stream;
      for (const part of reading.parts) stream.enqueue(part.slice());
      // Come whole already: the bytes are all there.
      if (reading.over) stream.close();
      else reading.joined.add(stream);
    },
    cancel() {
      if (mine) reading.joined.delete(mine);
    },
  });
  return new Response(first.body ? body : null, { status: first.status, statusText: first.statusText, headers: first.headers });
}
