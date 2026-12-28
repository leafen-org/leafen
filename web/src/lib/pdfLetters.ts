import { API_ROOT, LeafenTransportError, statusSaysServerAway } from "@/apiTransport";
import { createDiagnosticReference } from "./diagnosticTrace";
import { serverPath } from "./serverOrigin";

/**
 * Adobe's character collections, which a Korean, Japanese or Chinese font of
 * a PDF may name its letters by the numbers of, and nothing else. The server
 * has each one's letters (internal/filetext/pdfletters): a letter a line, the
 * first line's number 0, an empty line for a number that is no letter.
 */
const COLLECTIONS = ["Korea1", "Japan1", "GB1", "CNS1"] as const;
export type PdfCollection = (typeof COLLECTIONS)[number];

export function isPdfCollection(name: string): name is PdfCollection {
  return (COLLECTIONS as readonly string[]).includes(name);
}

const read = new Map<PdfCollection, Promise<readonly string[]>>();

/** A collection's letters by number, read from the server with the first PDF that asks for them; a server away is the error an import waits at. */
export function pdfLetters(collection: PdfCollection): Promise<readonly string[]> {
  const before = read.get(collection);
  if (before) return before;
  const letters = lettersFromServer(collection);
  read.set(collection, letters);
  letters.catch(() => read.delete(collection));
  return letters;
}

async function lettersFromServer(collection: PdfCollection) {
  let status = 0;
  try {
    const answer = await fetch(serverPath(`${API_ROOT}/document-preview/pdf-letters/${collection}.txt`), { credentials: "omit" });
    status = answer.status;
    if (answer.ok) return (await answer.text()).split("\n");
    throw new Error(`The letters of ${collection} didn't come: ${status}`);
  } catch (cause) {
    if (status >= 400 && !statusSaysServerAway(status, "")) throw cause;
    throw new LeafenTransportError(createDiagnosticReference(), cause);
  }
}
