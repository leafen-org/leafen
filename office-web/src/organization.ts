// The organization's template gallery, by the drive's API
// (internal/drive/v3/templates.go).
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer, folderForNew, type OfficeFile } from "./api";
import type { FileCapabilities, FileChange, FileResource } from "./filesWire.generated";
import type { Template, TemplateCategory, TemplateChange, TemplateList } from "./templatesWire.generated";

export type { TemplateCategory };
/** A template, with the fields the gallery asks for of it and of its file. */
export type OrganizationTemplate = Pick<Template, "fileId" | "categoryId" | "status" | "submitter" | "capabilities">
  & { file: Pick<FileResource, "name" | "mimeType" | "thumbnailLink"> };
/** The gallery, with the fields asked for of it. */
export type OrganizationGallery = Omit<TemplateList, "kind" | "templates"> & { templates: OrganizationTemplate[] };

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
/** Puts a file in the gallery, or a copy of it, named `name` where one is written for it. */
export async function submitTemplate(fileId: string, categoryId: string, copy: boolean, name?: string): Promise<void> {
  await answer(await fetchSignedIn(root, json("POST", { fileId, categoryId, copy, ...(copy && name && { name }) } satisfies TemplateChange)));
}

export async function updateTemplate(fileId: string, change: Pick<TemplateChange, "categoryId" | "status">): Promise<void> {
  await answer(await fetchSignedIn(`${root}/${encodeURIComponent(fileId)}`, json("PATCH", change)));
}

export async function removeTemplate(fileId: string): Promise<void> {
  await answer(await fetchSignedIn(`${root}/${encodeURIComponent(fileId)}`, { method: "DELETE" }));
}

/** A new file of a template, in the folder new files go to, under the template's name. */
export async function copyOfTemplate({ fileId, file }: OrganizationTemplate): Promise<OfficeFile> {
  return answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/copy?supportsAllDrives=true&fields=id,name,mimeType`, json("POST", { name: file.name, parents: [await folderForNew()] } satisfies FileChange)));
}
