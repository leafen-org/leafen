// What someone with no account puts in an app's files (the manifest's
// guests.files): files of this device's, chosen in the browser's own window or
// dropped in the app's screen, each sent to the server by their visit. An app's
// screen reaches neither; it hears what came of each, as the app's own.
import { pressedInApp } from "./appPress";
import { refusal } from "./refusals";

/** A file of the app's, as its screen is told of it. */
type Given = { file: string; pass: string; name: string; type: string; size: number };
type Told = { ok: true; files: Given[] | null } | { ok: false; error: string; message: string };

/** Asks the server by the guest's visit (guest.ts). */
type Asks = (route: string, init: { method: string; headers: Record<string, string>; body: File }) => Promise<Response>;

/** The most files one choice takes where the app names no number, and whatever it names. */
const oneAsked = 1, mostAsked = 20;

/** Has the guest choose files of theirs; undefined as they close the window with none. */
function chosen(most: number): Promise<File[] | undefined> {
  return new Promise((done) => {
    const input = document.createElement("input");
    input.type = "file";
    input.multiple = most > 1;
    input.addEventListener("change", () => done(input.files?.length ? [...input.files] : undefined), { once: true });
    input.addEventListener("cancel", () => done(undefined), { once: true });
    input.click();
  });
}

/** Takes a guest's files for the app's screen: `asked` as the screen says it, sent by their visit (`asks`). */
export async function takeFiles(asks: Asks, asked: { most?: unknown; blob?: unknown; name?: unknown }, language: string): Promise<Told> {
  const no = (code: unknown, message?: unknown): Told => ({ ok: false, ...refusal(language, code, message) });
  let files: File[];
  if (asked.blob instanceof Blob) {
    files = [new File([asked.blob], typeof asked.name === "string" && asked.name ? asked.name : "file", { type: asked.blob.type })];
  } else {
    if (!(await pressedInApp())) return no("not_pressed");
    const most = typeof asked.most === "number" && asked.most >= 1 ? Math.min(Math.floor(asked.most), mostAsked) : oneAsked;
    const picked = await chosen(most);
    if (!picked) return { ok: true, files: null };
    if (picked.length > most) return no("too_many_files");
    files = picked;
  }
  const given: Given[] = [];
  for (const file of files) {
    try {
      const response = await asks(`files?name=${encodeURIComponent(file.name)}`, { method: "POST", headers: { "Content-Type": file.type || "application/octet-stream" }, body: file });
      const body = (await response.json()) as { file?: Given; error?: unknown; message?: unknown };
      if (!response.ok || !body.file) return no(body.error, body.message);
      given.push(body.file);
    } catch {
      return no("unreachable");
    }
  }
  return { ok: true, files: given };
}
