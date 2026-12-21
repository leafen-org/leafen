// Signatures of a word document: the original puts their fields in the
// document itself; here the document, saved, is made a PDF beside it, and the
// drive puts the fields on that, asking for them as of any PDF. The PDF
// remembers which version of the document it was made of.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer } from "./api";
import { t } from "./i18n";
import { Said } from "./refusals";
import type { FileChange, FileResource } from "./filesWire.generated";
import type { Signature } from "./signaturesWire.generated";

const files = "/drive/v3/files";

/** Whether the person's organization lets them ask for signatures. */
export async function signaturesAllowed(fileId: string): Promise<boolean> {
  const about = await answer<Pick<Signature, "capabilities">>(await fetchSignedIn(`${files}/${encodeURIComponent(fileId)}/signature`));
  return about.capabilities.allowed === true;
}

/** Makes the document's PDF once what is unsaved is saved, and goes to where its fields are put. */
export async function askForSignatures(fileId: string, settle: () => Promise<boolean>, pdf: () => Promise<Uint8Array>): Promise<void> {
  if (!(await settle())) throw new Said(t("sign.unsaved"));
  const of = encodeURIComponent(fileId);
  const document = await answer<Pick<FileResource, "name" | "parents" | "headRevisionId">>(await fetchSignedIn(`${files}/${of}?supportsAllDrives=true&fields=name,parents,headRevisionId`));
  const bytes = await pdf();
  const name = `${document.name.replace(/\.[^.]+$/u, "")}.pdf`;
  const form = new FormData();
  const put = (parents?: string[]) => {
    form.set("metadata", new Blob([JSON.stringify({ name, mimeType: "application/pdf", ...(parents ? { parents } : {}) } satisfies FileChange)], { type: "application/json" }));
    form.set("file", new Blob([bytes as BlobPart], { type: "application/pdf" }));
    return fetchSignedIn("/drive/upload/v3/files?uploadType=multipart&supportsAllDrives=true&fields=id", { method: "POST", body: form });
  };
  // Beside the document, or in My Drive where its folder takes nothing of the person's.
  let response = await put(document.parents);
  if (response.status === 403 || response.status === 404) response = await put();
  const made = await answer<Pick<FileResource, "id">>(response);
  window.location.assign(`/drive/file/d/${made.id}/view?${new URLSearchParams({ requestEsignature: "1", source: fileId, revision: document.headRevisionId ?? "" })}`);
}
