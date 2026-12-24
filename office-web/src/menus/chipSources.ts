// What a smart chip names, as the @ menu offers it: the organization's people,
// the drive's files and the messenger's channels the person is in. In an Office
// file a chip is a link, its words the name: a person's is their address to
// write to, a file's and a channel's where they open here.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { serverUrl } from "@leafen/shared-web/serverOrigin";
import type { About } from "../aboutWire.generated";
import type { FileResource } from "../filesWire.generated";
import type { Person as PersonRecord, PersonList } from "../peopleWire.generated";
import { officeJson } from "../shownNames";

export type ChipKind = "person" | "file" | "space";
/** One to put in the file: its words, the link they go to, and what more the row shows. */
export type Chip = { kind: ChipKind; name: string; url: string; detail?: string; email?: string; mimeType?: string; id?: string };

/** How many the box shows at once. */
const most = 8;

type Person = Pick<PersonRecord, "displayName" | "emailAddress">;
/** The person themselves, whom the drive's suggestions leave out but the @ menu offers. */
let me: Promise<Person | null> | null = null;
const myself = () => (me ??= fetchSignedIn("/drive/v3/about?fields=user(displayName,emailAddress)")
  .then(async (answer) => (answer.ok ? ((await answer.json()) as Pick<About, "user">).user : null), () => null));

const personChip = ({ displayName, emailAddress }: Person): Chip =>
  ({ kind: "person", name: displayName || emailAddress, email: emailAddress, detail: emailAddress, url: `mailto:${emailAddress}` });

/** The organization's people whose names or addresses begin with what is typed, the person themselves among them. */
export async function peopleLike(text: string, signal: AbortSignal): Promise<Chip[]> {
  const answer = await fetchSignedIn(`/drive/v3/people?query=${encodeURIComponent(text.trim())}`, { signal }).catch(() => null);
  const { people = [] } = answer?.ok ? ((await answer.json()) as Partial<PersonList>) : {};
  const self = await myself();
  const typed = text.trim().toLowerCase();
  const mine = self && (!typed || `${self.displayName} ${self.emailAddress}`.toLowerCase().split(/\s+/u).some((word) => word.startsWith(typed)));
  return [...people, ...(mine ? [self] : [])].filter((one) => one.emailAddress).slice(0, most).map(personChip);
}

/** The person an address is, as the drive finds them, for a chip's look and what is drawn out of it. */
export async function personOf(email: string): Promise<Chip | null> {
  const self = await myself();
  if (self && self.emailAddress.toLowerCase() === email.toLowerCase()) return personChip(self);
  const answer = await fetchSignedIn(`/drive/v3/people?query=${encodeURIComponent(email)}`).catch(() => null);
  const { people = [] } = answer?.ok ? ((await answer.json()) as Partial<PersonList>) : {};
  const found = people.find((one) => one.emailAddress.toLowerCase() === email.toLowerCase());
  return found ? personChip(found) : null;
}

/** The drive's files, the lately opened first — but shortcuts and what the person took out of their views — or those named with what is typed. */
export async function filesLike(text: string, signal: AbortSignal): Promise<Chip[]> {
  const typed = text.trim().replace(/['\\]/gu, "\\$&");
  const which = typed ? `name contains '${typed}'` : "removedByMe = false and mimeType != 'application/vnd.google-apps.shortcut'";
  const query = new URLSearchParams({
    pageSize: String(most), fields: "files(id,name,mimeType,webViewLink)", orderBy: "viewedByMeTime desc",
    q: `trashed = false and mimeType != 'application/vnd.google-apps.folder' and ${which}`,
  });
  const answer = await fetchSignedIn(`/drive/v3/files?${query}`, { signal }).catch(() => null);
  const { files = [] } = answer?.ok ? await officeJson<{ files?: Pick<FileResource, "id" | "name" | "mimeType" | "webViewLink">[] }>(answer) : {};
  return files.map((file) => ({ kind: "file", id: file.id, name: file.name, mimeType: file.mimeType, url: file.webViewLink ?? serverUrl(`/drive/file/d/${file.id}/view`) }));
}

/** The messenger's channels the person is in, those named with what is typed. */
export async function spacesLike(text: string, signal: AbortSignal): Promise<Chip[]> {
  type Space = { id: string; name: string };
  const typed = text.trim().toLowerCase();
  const named: Space[] = [];
  // Read to its end, a page at a time: the channel typed may be on any.
  for (let cursor = ""; ; ) {
    const body = new URLSearchParams({ types: "public_channel,private_channel", exclude_archived: "true", limit: "1000", cursor });
    const answer = await fetchSignedIn("/messenger/api/users.conversations", { method: "POST", signal, headers: { "Content-Type": "application/x-www-form-urlencoded" }, body }).catch(() => null);
    const page = answer?.ok ? ((await answer.json()) as { ok?: boolean; channels?: Space[]; response_metadata?: { next_cursor?: string } }) : {};
    if (!page.ok) break;
    named.push(...(page.channels ?? []).filter((one) => !typed || one.name.toLowerCase().includes(typed)));
    if (!(cursor = page.response_metadata?.next_cursor ?? "")) break;
  }
  return named.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0)).slice(0, most)
    .map((one) => ({ kind: "space", id: one.id, name: one.name, url: serverUrl(`/messenger/archives/${encodeURIComponent(one.id)}`) }));
}

export const sources: Record<ChipKind, (text: string, signal: AbortSignal) => Promise<Chip[]>> = { person: peopleLike, file: filesLike, space: spacesLike };

/** The drive file a chip's link opens, where it is one of this server's. */
export function fileIdOf(url: string): string | null {
  return /\/(?:drive\/file\/d|office\/[a-z]+\/d)\/([^/?#]+)/u.exec(url)?.[1] ?? null;
}
