// What sharing asks of the drive beside the Drive API's own permissions and
// access proposals: letters about an item, requests for others, an invitation's
// link, the marks and limits on one item, and a person's spam and blocks.
import type { AccessProposalRecipient, CreateAccessProposalRequest } from "../accessProposalsWire.generated";
import { call, query, type DriveFile } from "../api";
import type { FileResource, GeneralAccess } from "../filesWire.generated";
import type { Letter, LetterSent } from "../lettersWire.generated";
import type { InvitationLink, WithoutAccess } from "../permissionsWire.generated";
import type { BlockedList, Report } from "../spamWire.generated";
import { together } from "../together";

/** Whom something goes to: someone at an address, or a group. */
export type Whom = AccessProposalRecipient;

/**
 * What a person can't do with an item and who set it so (Limit), whom an item's link opens it to (General) and the
 * audiences it may be opened to: the drive's contract's (contracts/drive-files-wire.json).
 */
export type { SharingLimit as Limit, GeneralAccess as General, TargetAudience } from "../filesWire.generated";
export type Scope = GeneralAccess["type"];

export type ReportReason = Report["reason"];

const file = (id: string) => `/drive/v3/files/${encodeURIComponent(id)}`;
const post = (body: object): RequestInit => ({ method: "POST", body: JSON.stringify(body) });

export const sharingApi = {
  /** Whether someone outside can open the item, what limits it for the person, and its general access. */
  beside: (id: string) =>
    together<Partial<Pick<FileResource, "leafenOutside" | "leafenLimits" | "leafenGeneral">>>(`${file(id)}${query({ fields: "leafenOutside,leafenLimits,leafenGeneral" })}`),

  /** Of some people, those who can't open an item yet. */
  withoutAccess: (id: string, people: string[]) =>
    call<WithoutAccess>(`${file(id)}/withoutAccess?${new URLSearchParams(people.map((each) => ["emailAddress", each]))}`).then((answer) => answer.emailAddresses),

  /** Mails people about an item: those with an account here, the rest named in `notSent`. */
  write: (id: string, letter: Letter) => call<Pick<LetterSent, "sent" | "notSent">>(`${file(id)}/letters`, post(letter)),

  /** Asks an item's owner to share it with others. */
  askFor: (id: string, recipients: Whom[], role: string, message: string) => call<void>(`${file(id)}/accessproposals`, post({ role, message, recipients } satisfies CreateAccessProposalRequest)),

  /** The link of an invitation to someone with no account here, to hand to them. */
  invitationLink: (id: string, permissionId: string) =>
    call<InvitationLink>(`${file(id)}/permissions/${encodeURIComponent(permissionId)}/invitation`, { method: "POST" }).then((made) => made.link),

  report: (id: string, reason: ReportReason, block: boolean) => call<void>(`${file(id)}/report`, post({ reason, block } satisfies Report)),
  notSpam: (id: string) => call<DriveFile>(file(id), { method: "PATCH", body: JSON.stringify({ spamByMe: false }) }),
  /** Takes an item out of the person's spam for good, or all of them. */
  deleteSpam: (id?: string) => call<void>(id ? `/drive/v3/spam/${encodeURIComponent(id)}` : "/drive/v3/spam", { method: "DELETE" }),

  blocked: () => call<BlockedList>("/drive/v3/blocked").then((answer) => answer.people),
  /** Blocks the owner of an item someone shared. */
  block: (fileId: string) => call<void>("/drive/v3/blocked", post({ fileId })),
  unblock: (personId: string) => call<void>(`/drive/v3/blocked/${encodeURIComponent(personId)}`, { method: "DELETE" }),
};
