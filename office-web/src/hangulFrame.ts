// The Hangul editor's studio in its frame. The frame has no origin, so that
// what a file makes it do stays in it; but no worker answers such a frame,
// and Chrome keeps nothing it reads, so the studio's engine — megabytes — came
// again in full at every opening. The page reads the studio's files instead,
// each as the frame asks for it by its name in the studio's folder, at its
// address on the server: the browser keeps them as it keeps the page's own,
// and without the server the drive's worker answers from what it keeps on
// this device. Their bytes go to the frame as they come, through a port only
// it holds; the frame opens itself from them (public/hangul-frame.js).

// The frame's one script, as this build has it: the page's rules allow it by
// the hash of the same file, which the build also puts beside the page.
import script from "../public/hangul-frame.js?raw";
import { readOnce } from "./readOnce";

/** Opens the studio in a frame already in the page: `address` is where its page is on the server. */
export async function openStudioFrame(frame: HTMLIFrameElement, address: URL): Promise<void> {
  const folder = new URL(".", address).href;
  const loaded = new Promise((resolve) => frame.addEventListener("load", resolve, { once: true }));
  frame.srcdoc = `<!doctype html><html><head><script>${script}</script></head><body></body></html>`;
  await loaded;
  const opened = new Promise<void>((resolve, reject) => {
    const hear = (event: MessageEvent) => {
      const said = (event.data as { leafenStudioFiles?: unknown } | null)?.leafenStudioFiles;
      if (event.source !== frame.contentWindow || (said !== "opened" && said !== "failed")) return;
      window.removeEventListener("message", hear);
      if (said === "opened") resolve();
      else reject(new Error("the editor's files didn't come"));
    };
    window.addEventListener("message", hear);
  });
  const { port1, port2 } = new MessageChannel();
  port1.onmessage = (event: MessageEvent<{ id: number; name: string }>) => void hand(port1, folder, event.data);
  frame.contentWindow?.postMessage({ leafenStudioFiles: { at: folder, search: address.search } }, "*", [port2]);
  await opened;
}

/** Reads one file of the studio's folder the frame asked for and hands it over as it comes: its status first, then its parts, then its end. */
async function hand(port: MessagePort, folder: string, { id, name }: { id: number; name: string }): Promise<void> {
  try {
    // Only a file of the studio's own folder, whatever the frame writes.
    const address = new URL(String(name), folder);
    if (!address.href.startsWith(folder) || address.search || address.hash) throw new Error("not the studio's");
    // One the page reads meanwhile itself, rhwp's WebAssembly, comes once for both.
    const answer = await readOnce(address.href);
    port.postMessage({ id, status: answer.status, type: answer.headers.get("Content-Type") ?? "" });
    const reader = answer.body?.getReader();
    for (let part = await reader?.read(); part && !part.done; part = await reader?.read()) {
      const bytes = part.value.byteOffset === 0 && part.value.byteLength === part.value.buffer.byteLength ? part.value.buffer : part.value.slice().buffer;
      port.postMessage({ id, part: bytes }, [bytes]);
    }
    port.postMessage({ id, end: true });
  } catch {
    port.postMessage({ id, failed: true });
  }
}
