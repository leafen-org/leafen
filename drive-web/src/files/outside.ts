// The editors outside Leafen an administrator added: which of them open a
// file, by its ending, offered beside Leafen's own under Open with.
import { openPlace } from "../shell/openPlace";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { serviceAnswers } from "@leafen/shared-web/serverServices";
import type { DriveFile } from "../api";
import type { OutsideEditor as Editor, OutsideEditorList } from "../outsideEditorsWire.generated";

export type OutsideEditor = Pick<Editor, "id" | "name" | "fileExtensions">;

let asked: Promise<void> | null = null;
let known: OutsideEditor[] = [];

/** Forgets them, as someone else signs in. */
export function forgetOutsideEditors(): void {
  asked = null;
  known = [];
}

/** Asks once a page which there are. */
export function knowOutsideEditors(): Promise<void> {
  // They open under the office's path: none while the server has the office off (shared-web serverServices.ts).
  asked ??= serviceAnswers("office").then((office) => (office ? fetchSignedIn("/drive/v3/outsideEditors") : new Response(null, { status: 404 })))
    .then(async (response) => {
      if (response.ok) known = ((await response.json()) as OutsideEditorList).outsideEditors;
    })
    .catch(() => undefined);
  return asked;
}

/** Those that open a file. */
export function outsideEditorsFor(file: DriveFile): OutsideEditor[] {
  const ending = /\.([a-z0-9]+)$/iu.exec(file.name)?.[1]?.toLowerCase() ?? "";
  return known.filter(({ fileExtensions }) => fileExtensions.includes(ending));
}

export function openOutside(file: DriveFile, editor: OutsideEditor): void {
  openPlace(`/office/outside/${encodeURIComponent(editor.id)}/d/${encodeURIComponent(file.id)}/edit`);
}
