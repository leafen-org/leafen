// A new blank file of one of the editors' kinds, from the New menu and its
// keys.
import { openPlaceLater } from "../shell/openPlace";
import { madeNew } from "@leafen/shared-web/madeNew";
import { makeNew } from "@leafen/shared-web/offlineMade";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { madeWith } from "@leafen/shared-web/workbookLocale";
import { upload, type DriveFile } from "../api";
import { personNow } from "../asPerson";
import { t } from "../i18n";
import { refusalOf } from "../refusals";
import { editorAddress, kinds, type OfficeKind } from "./editors";

/**
 * Makes a new blank file of a kind in a folder — the editors' own blank file,
 * under its untitled name — and opens it in its editor, in a tab opened at once so a browser lets
 * it open. Without the server it is made on this device, where offline is on, and goes to the
 * folder once the drive answers (shared-web offlineMade.ts).
 */
export async function newOfficeFile(kind: OfficeKind, parent: string): Promise<DriveFile> {
  // A tab opened at once, which a browser lets the editor open in; the app's window goes there itself.
  const tab = openPlaceLater();
  const person = personNow();
  try {
    const template = await fetchSignedIn(`/office/engine/template/blank.${kinds[kind].ext}`);
    if (!template.ok) throw await refusalOf(template);
    const name = `${t(kinds[kind].untitled)}.${kinds[kind].ext}`;
    const file = new File([await template.blob()], name, { type: kinds[kind].makes ?? kinds[kind].mimeTypes[0] });
    const made = (await makeNew({ person, file, parent, blank: true, away: template.headers.has("X-Leafen-Kept") },
      (id) => upload(person, file, parent, () => undefined, new AbortController().signal, name, { id, appProperties: madeWith(file.type) }))) as DriveFile;
    const address = editorAddress(made);
    // Marked as just made: left as it was made, it goes again (office-web untouchedNew.ts).
    if (address) tab.to(madeNew(address, made.version));
    else tab.no();
    return made;
  } catch (error) {
    tab.no();
    throw error;
  }
}
