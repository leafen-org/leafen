// What the window that lets other Leafens take something by a link asks of the server, and what it is answered
// (contracts/bring-in-wire.json; internal/app/take_links_routes.go): what would go of the things chosen, the links the
// person made of one, a new one, one made anew, ended, and its file.
import { API_ROOT, fetchSignedIn } from "./signedInRequests";
import { serverPath } from "./serverOrigin";
import type { TakeLink, TakeLinkCreateRequest, TakeLinkOfferRequest, TakeLinkOffers, TakeLinkRenewRequest, TakeLinks, TakeLinkSubmission, TakeLinkSubmissionRequest, Thing } from "./bringInWire.generated";

export type {
  About, Contents, Count, Need, Offer, OfferedRole, Said, TakeLink as TakeLinkMade, TakeLinkFollows as Follows, TakeLinkOffers as Offered, TakeReach as Reach, Thing,
} from "./bringInWire.generated";
type TakeLinkMade = TakeLink;

/** Why the server did nothing, in its words; "" where its answer never came. */
export class NotTaken extends Error {
  constructor(readonly said: string, readonly code = "") {
    super(said || "no answer");
  }
}

async function ask<Answer>(path: string, method = "GET", body?: object): Promise<Answer> {
  let response: Response;
  try {
    response = await fetchSignedIn(`${API_ROOT}${path}`, { method, ...(body ? { body: JSON.stringify(body) } : {}) });
  } catch {
    throw new NotTaken("");
  }
  if (response.status === 204) return undefined as Answer;
  const answer = await response.json().catch(() => null) as (Answer & { error?: { code?: string; message?: string } }) | null;
  if (!response.ok || !answer) throw new NotTaken(answer?.error?.message ?? "", answer?.error?.code);
  return answer;
}

/** The most things one link gives (internal/bringin PartsMost). */
export const thingsMost = 50;

/** What would go of the things, and what would stay. */
export const offersOf = (things: Thing[], shapeOnly: boolean) => ask<TakeLinkOffers>("/take-links/offer", "POST", { things, shapeOnly } satisfies TakeLinkOfferRequest);

/** The links the person made with a thing in it, the last one first. */
export const linksOf = async ({ kind, id }: Thing) => (await ask<TakeLinks>(`/take-links?${new URLSearchParams({ kind, id })}`)).links;

export const makeLink = (made: TakeLinkCreateRequest) => ask<TakeLinkMade>("/take-links", "POST", made);
export const readLink = (id: string) => ask<TakeLinkMade>(`/take-links/${encodeURIComponent(id)}`);
/** Has the link give the things as they are now, at the same address; `follow` has it give them so from then on, or as they are at this moment alone. */
export const renewLink = (id: string, renewed: TakeLinkRenewRequest = {}) => ask<TakeLinkMade>(`/take-links/${encodeURIComponent(id)}/renew`, "POST", renewed);
export const endLink = (id: string) => ask<undefined>(`/take-links/${encodeURIComponent(id)}`, "DELETE");

/** What to put in a repository of the maker's, and in the list's, to have what the link gives reviewed: of its file as it is at this moment. */
export const submissionOf = (id: string, asked: TakeLinkSubmissionRequest) => ask<TakeLinkSubmission>(`/take-links/${encodeURIComponent(id)}/submission`, "POST", asked);

/** The link's file, for its maker to put anywhere else; `sha256` asks for the one that is, not for what the link gives by now. */
export async function fileOf(id: string, sha256 = ""): Promise<Blob> {
  let response: Response;
  try {
    response = await fetchSignedIn(`${API_ROOT}/take-links/${encodeURIComponent(id)}/file${sha256 ? `?${new URLSearchParams({ sha256 })}` : ""}`);
  } catch {
    throw new NotTaken("");
  }
  if (!response.ok) throw new NotTaken(((await response.json().catch(() => null)) as { error?: { message?: string } } | null)?.error?.message ?? "");
  return response.blob();
}

/** Where a service that hasn't the pages' window for it asks for the list: the pages' start screen, which opens it. */
export const submitAddress = (id: string) => serverPath(`/#submit=${encodeURIComponent(id)}`);

/**
 * The thing an address of this server's opens, as each service's own "Copy link" gives it: a page or a database, a
 * channel, a file or a folder of the drive's, a file open in the office, an app. Null for any other address.
 */
export function thingAt(typed: string): Thing | null {
  let address: URL;
  try {
    address = new URL(typed.trim(), window.location.origin);
  } catch {
    return null;
  }
  const servers = [window.location.origin, new URL(serverPath("/"), window.location.href).origin];
  if (!servers.includes(address.origin)) return null;
  const [first = "", ...rest] = address.pathname.split("/").filter(Boolean).map((part) => {
    try {
      return decodeURIComponent(part);
    } catch {
      return "";
    }
  });
  const named = (id: string | undefined, kind: string) => (id ? { kind, id } : null);
  if (first === "p") return named(rest[0], "pages.page");
  if (first === "pages") return rest.length === 1 ? named(rest[0], "pages.page") : null;
  if (first === "messenger") return named(rest.find((part) => /^C[0-9A-Z]{6,}$/u.test(part)), "messenger.channel");
  if (first === "drive") {
    if (rest[0] === "folders") return named(rest[1], "drive.files");
    return rest[0] === "file" && rest[1] === "d" ? named(rest[2], "drive.files") : null;
  }
  if (first === "office") return rest[1] === "d" ? named(rest[2], "drive.files") : null;
  return first === "a" && !rest[0]?.startsWith("_") && !address.pathname.startsWith("/a/_") ? named(rest[0], "apps.app") : null;
}
