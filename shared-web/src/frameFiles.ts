// Files of a package's folder handed to a frame with no origin of its own. No worker answers such a frame, and what it
// reads the browser keeps for that one opening alone, so an engine — tens of megabytes — came again in full each time.
// The page around it reads them instead, at their addresses on the server, where the browser keeps them as it keeps the
// page's own, and hands their bytes over as they come, through a port only the frame holds. The frame gets nothing it
// couldn't read itself: files of the one folder it was opened from, a program anyone may have, and no sign-in.

type Asked = { id: number; name: string; again?: boolean };

/**
 * A separator, a dot or a percent sign written encoded, in a name or in the folder a screen named. The address still
 * reads as one of the folder here, but a proxy before the server may undo it and walk out of the folder, and the page,
 * signed in, would read what is there for the frame. No file of a package has one; the frame reads such a name itself.
 */
const HIDDEN_STEP = /%(?:25|2e|2f|5c)/iu;

/**
 * Whether the two an answer is cloned into bring the same bytes here, not each its own, as in Firefox where its body is a
 * stream made in a page (the pages' own requests, web requestDeadline.ts): handed to a frame by one reader, they are gone
 * for the other — what the page meant to keep of an engine came with nothing in it, and so did a font two asked for at once.
 */
let shared: Promise<boolean> | undefined;
const clonesShare = (): Promise<boolean> => (shared ??= (async () => {
  const one = new Response(new ReadableStream<Uint8Array>({ start: (parts) => (parts.enqueue(new Uint8Array(1)), parts.close()) }));
  const [mine, other] = await Promise.all([one.clone(), one].map(({ body }) => body?.getReader().read()));
  return mine?.value?.buffer === other?.value?.buffer;
})().catch(() => true));

/** Answers a port's asks for files of `folder`, each read by `read`. */
export function handFiles(port: MessagePort, folder: string, read: (address: string, again: boolean) => Promise<Response>): void {
  port.onmessage = (event: MessageEvent<Asked>) => void hand(port, folder, event.data, read);
}

/** Reads one file the frame asked for and hands it over as it comes: its status and what is said of it first, then its parts, then its end. */
async function hand(port: MessagePort, folder: string, { id, name, again }: Asked, read: (address: string, again: boolean) => Promise<Response>): Promise<void> {
  try {
    // Only a file of the folder, whatever the frame writes.
    const address = new URL(String(name), folder);
    if (!address.href.startsWith(folder) || address.search || address.hash || HIDDEN_STEP.test(address.pathname)) throw new Error("not of the folder");
    const answer = await read(address.href, again === true);
    port.postMessage({
      id, status: answer.status, type: answer.headers.get("Content-Type") ?? "",
      length: answer.headers.get("Content-Length") ?? "", unpacked: answer.headers.get("X-Leafen-Unpacked-Length") ?? "",
    });
    const heldToo = await clonesShare();
    const reader = answer.body?.getReader();
    for (let part = await reader?.read(); part && !part.done; part = await reader?.read()) {
      const whole = !heldToo && part.value.byteOffset === 0 && part.value.byteLength === part.value.buffer.byteLength;
      const bytes = whole ? part.value.buffer : part.value.slice().buffer;
      port.postMessage({ id, part: bytes }, [bytes]);
    }
    port.postMessage({ id, end: true });
  } catch {
    port.postMessage({ id, failed: true });
  }
}
