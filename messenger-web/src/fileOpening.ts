// What pressing a file opens, wherever it stands, as Slack's: a picture its
// view; a Word, Excel, PowerPoint or Hangul file or a PDF its pages, large
// (DocumentViewer.tsx); any other file its details beside the conversation,
// a text file's words among them (useFileOpening.tsx). Every place a file is
// pressed asks here — a message's card, a conversation's "파일 및 링크", the
// Files tab, search and a canvas's card —, and the one host opens it.
import { officeReadingOf } from "@leafen/shared-web/officeReading";
import { answeringServices, serviceAnswersNow } from "@leafen/shared-web/serverServices";

import { broadcast } from "./liveBus";
import type { ShownFile } from "./MessageFiles";

export type Opening = "picture" | "document" | "details";

// Which services the server has on, read once the messages load, before a file is pressed.
void answeringServices();

/** The pictures a browser shows by themselves, as the messages draw them. */
export const PICTURES = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

export const isPdf = (file: Pick<ShownFile, "name" | "mimetype">) => file.mimetype === "application/pdf" || /\.pdf$/iu.test(file.name);

/** How a file opens: by its bytes where it has an address, else by its details. */
export function openingOf(file: ShownFile): Opening {
  if (!file.url || file.away || file.clip) return "details";
  if (PICTURES.has(file.mimetype)) return "picture";
  // An office file is read by the office's reading module: with the office off on the server, its details, to download (shared-web serverServices.ts).
  return (officeReadingOf(file.name, file.mimetype) && serviceAnswersNow("office")) || isPdf(file) ? "document" : "details";
}

/** Opens a file as its kind opens; sender and at are who sent it and when, which its view says. */
export function openFile(file: ShownFile, sender: string, at?: Date): void {
  broadcast({ type: "open_file", file, sender, at: at?.getTime() });
}
