// What an app has kept on its person's device: the browser's own download —
// but not in Leafen's phone app, whose window takes none (a text took the
// app's place on the screen, anything else went nowhere). There the page
// around the app's place saves the file as it does its own (the pages'
// lib/deviceFiles.ts), where it says it can: a phone app from before 0.10.3
// says nothing, and an app hears that nothing is saved there.
import { inPhoneApp } from "@leafen/shared-web/packagedOrigins";

/** Saves a file on the device; false where it couldn't. One its person closed the window of counts as saved, as in a browser. */
type Saves = (file: Blob, name: string) => Promise<boolean>;
/** Why nothing was saved, by its code (refusals.ts); undefined once saving has begun. */
type NotSaved = "not_here" | "failed" | "unreachable" | undefined;

let around: Saves | undefined;

/** Says how the page around this place saves files, or that it saves none. */
export function savedByPage(saves: Saves | undefined): void {
  around = saves;
}

/** Saves what an app made, or what an address of this server's holds. */
export async function saveOnDevice(what: Blob | string, name: string): Promise<NotSaved> {
  if (inPhoneApp()) {
    if (!around) return "not_here";
    let file = what;
    if (typeof file === "string") {
      try {
        const response = await fetch(file);
        if (!response.ok) return "failed";
        file = await response.blob();
      } catch {
        return "unreachable";
      }
    }
    return (await around(file, name)) ? undefined : "failed";
  }
  const address = typeof what === "string" ? what : URL.createObjectURL(what);
  // As a download, and never as this page going there.
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  if (typeof what !== "string") setTimeout(() => URL.revokeObjectURL(address), 60_000);
  return undefined;
}
