// A file of the app's own, under ui/ in its package, handed to its screen as
// bytes (sdk/platform/ui/leafen.js asset): its frame, with no origin, can load
// a picture or a script of the app's but read none, and a screen that computes
// itself — a WebAssembly module, a model, a table — has to. The name leads to
// the app's own files and nowhere else.
import { standingBy } from "@leafen/shared-web/serverBack";
import { refusal } from "./refusals";

/** Reads the file by its name under ui/, from the folder this person's screen opens in, and answers what the screen is told. */
export async function assetFor(language: string, folder: string, name: unknown): Promise<object> {
  const no = (code: string) => ({ ok: false, ...refusal(language, code) });
  if (typeof name !== "string" || !name || name.length > 500 || name.split("/").some((part) => part === "" || part === "." || part === "..") || /[\\\p{Cc}]/u.test(name)) return no("request");
  try {
    const response = await fetch(folder + name.split("/").map(encodeURIComponent).join("/"), { credentials: "omit", redirect: "error" });
    if (!response.ok) return no(standingBy(response.status) === "away" ? "unreachable" : "file_not_found");
    return { ok: true, bytes: await response.arrayBuffer() };
  } catch {
    return no("unreachable");
  }
}
