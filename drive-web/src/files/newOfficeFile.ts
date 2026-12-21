// A new blank file of one of the editors' kinds, from the New menu and its
// keys.
import { openPlaceLater } from "../shell/openPlace";
import { madeNew } from "@leafen/shared-web/madeNew";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { upload, type DriveFile } from "../api";
import { personNow } from "../asPerson";
import { t } from "../i18n";
import { refusalOf } from "../refusals";
import { editorAddress, kinds, type OfficeKind } from "./editors";

/**
 * Makes a new blank file of a kind in a folder — the editors' own blank file,
 * under the original's untitled name — and opens it in its editor, in a tab
 * opened at once so a browser lets it open.
 */
export async function newOfficeFile(kind: OfficeKind, parent: string): Promise<DriveFile> {
  // A tab opened at once, which a browser lets the editor open in; the app's window goes there itself.
  const tab = openPlaceLater();
  const person = personNow();
  try {
    const template = await fetchSignedIn(`/office/engine/template/blank.${kinds[kind].ext}`);
    if (!template.ok) throw await refusalOf(template);
    const name = `${t(kinds[kind].untitled)}.${kinds[kind].ext}`;
    const file = new File([await template.blob()], name, { type: kinds[kind].mimeTypes[0] });
    const made = await upload(person, file, parent, () => undefined, new AbortController().signal);
    const address = editorAddress(made);
    // Marked as just made: left as it was made, it goes as the original's untitled files do.
    if (address) tab.to(madeNew(address, made.version));
    else tab.no();
    return made;
  } catch (error) {
    tab.no();
    throw error;
  }
}
