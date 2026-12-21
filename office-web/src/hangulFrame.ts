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
import { handFiles } from "@leafen/shared-web/frameFiles";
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
  // One the page reads meanwhile itself, rhwp's WebAssembly, comes once for both.
  handFiles(port1, folder, (address) => readOnce(address));
  // Light or dark as the page is: the studio would go by the device (public/hangul-frame.js).
  const theme = document.documentElement.dataset.theme === "dark" ? "dark" : "light";
  frame.contentWindow?.postMessage({ leafenStudioFiles: { at: folder, search: address.search, theme } }, "*", [port2]);
  await opened;
}

