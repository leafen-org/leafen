// The organization's template gallery, by the drive's API
// (internal/drive/v3/templates.go).
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer, folderForNew, type OfficeFile } from "./api";
import type { FileCapabilities } from "./filesWire.generated";

export type TemplateCategory = { id: string; name: string; builtIn: boolean };
export type OrganizationTemplate = {
  fileId: string;
  categoryId?: string;
  status: "PENDING" | "APPROVED" | "DECLINED";
  submitter: { displayName: string; emailAddress: string; me: boolean };
  capabilities: { canChangeCategory: boolean; canRemove: boolean };
  file: { name: string; mimeType: string; thumbnailLink?: string };
};
export type OrganizationGallery = {
  enabled: boolean;
  submission: "OPEN" | "MODERATED" | "RESTRICTED";
  organizationName: string;
  canSubmit: boolean;
  canManage: boolean;
  categories: TemplateCategory[];
  templates: OrganizationTemplate[];
};

const root = "/drive/v3/templates";
const json = (method: string, body: unknown): RequestInit => ({ method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

export async function organizationTemplates(mimeTypes: string[]): Promise<OrganizationGallery> {
  const fields = "enabled,submission,organizationName,canSubmit,canManage,categories,templates(fileId,categoryId,status,submitter,capabilities,file(name,mimeType,thumbnailLink))";
  return answer(await fetchSignedIn(`${root}?${new URLSearchParams({ mimeTypes: mimeTypes.join(","), fields })}`));
}

/** Whether the person may share a file, as putting it in the gallery does, and copy it. */
export async function mayGive(fileId: string): Promise<Pick<FileCapabilities, "canShare" | "canCopy">> {
  const { capabilities } = await answer<{ capabilities: Pick<FileCapabilities, "canShare" | "canCopy"> }>(
    await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=capabilities(canShare,canCopy)`));
  return capabilities;
}

/** Puts a file in the gallery, or a copy of it: everyone in the organization may open it from then on. */
export async function submitTemplate(fileId: string, categoryId: string, copy: boolean): Promise<void> {
  await answer(await fetchSignedIn(root, json("POST", { fileId, categoryId, copy })));
}

export async function updateTemplate(fileId: string, change: { categoryId?: string; status?: "APPROVED" | "DECLINED" }): Promise<void> {
  await answer(await fetchSignedIn(`${root}/${encodeURIComponent(fileId)}`, json("PATCH", change)));
}

export async function removeTemplate(fileId: string): Promise<void> {
  await answer(await fetchSignedIn(`${root}/${encodeURIComponent(fileId)}`, { method: "DELETE" }));
}

/** A new file of a template, in the folder new files go to, under the template's name. */
export async function copyOfTemplate({ fileId, file }: OrganizationTemplate): Promise<OfficeFile> {
  return answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/copy?supportsAllDrives=true&fields=id,name,mimeType`, json("POST", { name: file.name, parents: [await folderForNew()] })));
}
