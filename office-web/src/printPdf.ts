// Prints a PDF the editor made: the browser's print window over the page,
// the PDF in a hidden frame of it.

/** How long the frame stays for the print window, which tells no one when it closed. */
const stay = 10 * 60_000;

/** Leafen's app on Linux prints a PDF downloaded under this name itself: its WebKit shows a PDF but prints no frame of one. */
const printedByApp = "leafen-print.pdf";

export function printPdf(bytes: Uint8Array): void {
  const address = URL.createObjectURL(new Blob([bytes as BlobPart], { type: "application/pdf" }));
  if (document.documentElement.hasAttribute("data-leafen-app-window") && /Linux/u.test(navigator.userAgent)) {
    const link = Object.assign(document.createElement("a"), { href: address, download: printedByApp });
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(address), stay);
    return;
  }
  const frame = document.createElement("iframe");
  frame.style.cssText = "position: fixed; width: 0; height: 0; border: 0; visibility: hidden;";
  // The frame prints without being given the keys: they stay in the document, where the next one goes once the window
  // is closed, and a letter being put together there isn't dropped, as it is where the keys go straight to another frame.
  frame.addEventListener("load", () => frame.contentWindow?.print(), { once: true });
  // As an attribute: the engine's own hidden frames are told by their `src` property (craft-host.js printedHere).
  frame.setAttribute("src", address);
  document.body.append(frame);
  window.setTimeout(() => {
    frame.remove();
    URL.revokeObjectURL(address);
  }, stay);
}
