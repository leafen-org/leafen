// The files of ui/vendor — the engines and the fonts, kept zstd-compressed,
// which the server sends so to a browser that unpacks zstd as it arrives and
// unpacked to one that doesn't (internal/keptzstd) —: read as an editor needs
// them, or ahead of it, by the way the page has of reading them.

export const vendor = new URL("./vendor/", import.meta.url);

/**
 * A file of ui/vendor, as a response; `counted` hears its bytes as they come,
 * as they cross the line: one the package keeps compressed (the engines'
 * WebAssembly, the fonts) the server sends compressed and the browser unpacks
 * as it comes (internal/keptzstd), larger than its answer's length, and what
 * comes of it is counted at that length's share of the size it says the file
 * has unpacked.
 */
export async function unpacked(path, type, counted, init) {
  const answer = await readFile(new URL(path, vendor).href, init);
  if (!answer.ok || !answer.body) throw new Error(`couldn't load ${path}: ${answer.status}`);
  let body = answer.body;
  if (counted) {
    const sent = Number(answer.headers.get("Content-Length") ?? 0);
    const whole = Number(answer.headers.get("X-Leafen-Unpacked-Length") ?? 0);
    const share = sent && whole ? sent / whole : 1;
    counted.there(sent || whole);
    body = body.pipeThrough(new TransformStream({ transform: (chunk, out) => (counted.come(chunk.byteLength * share), out.enqueue(chunk)) }));
  }
  return new Response(body, { headers: { "Content-Type": type } });
}

let readFile = (address, init) => fetch(address, init);

/**
 * Has the engines' WebAssembly and the fonts read by `read` (address, init) in
 * place of the browser's own request, where the page has a way that keeps
 * them when the browser doesn't: the office's page, which keeps them apart
 * from the browser's cache (a busy one drops them, WebKit keeps none so
 * large), and a page's file's frame, which has no origin, through the page
 * around it. What is read ahead is looked for there too.
 */
export function readFilesWith(read) {
  readFile = read;
}

/**
 * Reads a file ahead where it isn't kept: into the browser's cache by a link, which goes on as the page is left, then
 * from there to where the page keeps it apart (readFilesWith), which a busy browser's cache doesn't drop.
 */
export async function readAheadOnce(href) {
  if (await kept(href)) return;
  await prefetch(href);
  await kept(href);
}

/**
 * Asks the browser to read a file into its cache, as the page's own files
 * are asked for with no origin named — the browser keeps the two apart, and
 * what it read ahead would be read again —; settles once it has come or failed.
 */
function prefetch(href) {
  return new Promise((done) => {
    const link = Object.assign(document.createElement("link"), { rel: "prefetch", as: "fetch", href });
    link.onload = link.onerror = () => done();
    document.head.append(link);
  });
}

/** Whether the browser reads a file ahead by a link: WebKit has the link no meaning, and reads nothing of it. */
export const linksAhead = () => document.createElement("link").relList?.supports?.("prefetch") === true;

/**
 * Reads a file through by the page's own request, as its editor will ask for it, its bytes let go as they come: the
 * browser keeps it, and one it keeps already comes from there, the server asked nothing. (Asked only from its cache,
 * WebKit answers a file it hasn't with an error in the console.) Settles once it has come or failed.
 */
export async function readThrough(href) {
  try {
    const reader = (await fetch(href, { cache: "force-cache", credentials: "same-origin", priority: "low" })).body?.getReader();
    while (reader && !(await reader.read()).done);
  } catch {
    // The editor reads it as a file opens.
  }
}

/**
 * Whether the browser keeps a file, the server asked nothing and its bytes not read: in its cache, or where the page
 * keeps it apart (readFilesWith), which a busy browser's cache doesn't drop.
 */
async function kept(href) {
  const answer = await readFile(href, { cache: "only-if-cached", mode: "same-origin", credentials: "same-origin" }).catch(() => null);
  void answer?.body?.cancel().catch(() => undefined);
  return Boolean(answer?.ok);
}
