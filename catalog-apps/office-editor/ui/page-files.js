// This screen's large files — the engines' WebAssembly, the fonts — read
// through the page around it. The frame has no origin, so the browser keeps
// what it reads for this one opening alone, and tens of megabytes came again
// each time a page's file was opened. The page reads them at the same
// addresses, where the browser keeps them as it keeps the page's own, and
// hands their bytes over as they come, through a port of this frame's
// (Leafen's shared-web/src/frameFiles.ts). A Leafen that doesn't say it does
// (`context.handsFiles`) leaves the frame to read them itself, as does a file
// the page couldn't read.

const nonce = new URLSearchParams(location.hash.slice(1)).get("leafen");

/** Whether the page around hands this screen its files. */
export const pageHandsFiles = (context) => Boolean(context.handsFiles && nonce);

/**
 * Gives the page a port to hand files over through: those of this screen's
 * folder, or of one `under` it — for a frame in this screen, which asks on
 * the port's other end itself.
 */
export function handFilesTo(port, under = "") {
  window.parent.postMessage({ type: "leafen:files", nonce, under }, "*", [port]);
}

/** The way to read a file of this screen's folder by the page, as fetch does; null where the page hands none over. */
export function filesByPage(context) {
  if (!pageHandsFiles(context)) return null;
  const folder = new URL("./", import.meta.url).href;
  const { port1: port, port2 } = new MessageChannel();
  const asked = new Map();
  let count = 0;
  port.onmessage = ({ data }) => {
    const one = asked.get(data.id);
    if (!one) return;
    if ("status" in data) {
      const headers = { "Content-Type": data.type || "application/octet-stream" };
      if (data.length) headers["Content-Length"] = data.length;
      if (data.unpacked) headers["X-Leafen-Unpacked-Length"] = data.unpacked;
      one.headed = true;
      one.answered(new Response(one.body, { status: data.status, headers }));
    } else if (data.part) {
      one.parts.enqueue(new Uint8Array(data.part));
    } else {
      asked.delete(data.id);
      if (data.end) one.parts.close();
      else if (one.headed) one.parts.error(new TypeError("Failed to fetch"));
      else one.failed(new TypeError("Failed to fetch"));
    }
  };
  handFilesTo(port2);
  const byPage = (name, again) => new Promise((answered, failed) => {
    const id = (count += 1), one = { answered, failed, headed: false };
    one.body = new ReadableStream({ start: (parts) => void (one.parts = parts) });
    asked.set(id, one);
    port.postMessage({ id, name, again });
  });
  return (address, init) => {
    const href = String(address);
    if (!href.startsWith(folder)) return fetch(href, init);
    return byPage(href.slice(folder.length), init?.cache === "reload").catch(() => fetch(href, init));
  };
}
