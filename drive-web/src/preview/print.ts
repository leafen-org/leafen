// Printing what the preview shows: a PDF as the browser prints one, a picture
// or a text alone on the paper, an office file's pages as they are drawn.
import { api, type DriveFile } from "../api";
import type { Shown } from "./kinds";

/** A frame off the page that holds what is printed, until the print is over. */
function frame(): HTMLIFrameElement {
  document.getElementById("pv-print")?.remove();
  const made = document.createElement("iframe");
  made.id = "pv-print";
  made.setAttribute("aria-hidden", "true");
  // A sheet's size, out of the way of every press: WebKit counts a printed page's vh from the frame on screen, so a
  // picture printed from a frame a pixel high was left out.
  made.style.cssText = "position:fixed;width:186mm;height:273mm;right:0;bottom:0;border:0;opacity:0;pointer-events:none;z-index:-1";
  document.body.append(made);
  return made;
}

async function printAlone(content: (document: Document) => HTMLElement): Promise<void> {
  const holder = frame();
  const inside = holder.contentDocument;
  if (!inside || !holder.contentWindow) return;
  const style = inside.createElement("style");
  style.textContent = "@page{margin:12mm}body{margin:0}img{max-width:100%;max-height:96vh}pre{white-space:pre-wrap;overflow-wrap:anywhere;font:11px/1.4 monospace}table{border-collapse:collapse;font:11px sans-serif}td,th{border:1px solid;padding:2px 6px}";
  inside.head.append(style);
  const body = content(inside);
  inside.body.append(body);
  await Promise.all([...inside.images].map((image) => image.decode().catch(() => undefined)));
  holder.contentWindow.focus();
  holder.contentWindow.print();
}

export async function printFile(file: DriveFile, shown: Shown): Promise<void> {
  if (shown === "pdf") {
    const address = await api.contentLink(file.id);
    // Leafen's app on Linux prints a PDF downloaded under this name itself: its WebKit shows a PDF but prints no frame of one.
    if (document.documentElement.hasAttribute("data-leafen-app-window") && /Linux/u.test(navigator.userAgent)) {
      const held = URL.createObjectURL(await (await fetch(address)).blob());
      Object.assign(document.createElement("a"), { href: held, download: "leafen-print.pdf" }).click();
      window.setTimeout(() => URL.revokeObjectURL(held), 60_000);
      return;
    }
    const holder = frame();
    holder.onload = () => {
      holder.contentWindow?.focus();
      holder.contentWindow?.print();
    };
    holder.src = address;
    return;
  }
  if (shown === "image") {
    const address = await api.contentLink(file.id);
    return printAlone((inside) => {
      const picture = inside.createElement("img");
      picture.src = address;
      picture.alt = file.name;
      return picture;
    });
  }
  if (shown === "text" || shown === "markdown" || shown === "table" || shown === "sheet") {
    // A sheet is drawn only as far as it was scrolled: all the cells it uses are drawn first.
    await (document.querySelector(".preview .pv-sheet .light") as { sheetRead?: { drawUsed?: () => Promise<void> } } | null)?.sheetRead?.drawUsed?.();
    const drawn = document.querySelector(".preview .pv-table, .preview .pv-sheet .grid table, .preview [data-text]");
    if (!drawn) return;
    // What the preview cut it says on paper too, at its head, as on screen.
    const cut = [...document.querySelectorAll(".preview .pv-cut")].map((note) => note.textContent ?? "");
    return printAlone((inside) => {
      const page = inside.createElement("div");
      for (const said of cut) {
        const note = inside.createElement("p");
        note.textContent = said;
        page.append(note);
      }
      if (shown !== "text") page.append(inside.importNode(drawn, true));
      else {
        const text = inside.createElement("pre");
        text.textContent = drawn.textContent;
        page.append(text);
      }
      return page;
    });
  }
  window.print();
}
