// A PDF's electronic signatures, by the drive's API (files/{id}/signature):
// the fields to sign it was given, the request it is of, and what each signer
// gives.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer } from "../refusals";

export type FieldType = "signature" | "initials" | "name" | "text" | "date";
/** In parts of a page as it is shown, from its top left. */
export type Rect = { x: number; y: number; w: number; h: number };
export type SignField = { id: string; signer: number; type: FieldType; page: number; rect: Rect; label?: string; fontSize?: number };
export type Places = { signers: string[]; fields: SignField[] };
/** A signature: words, or a drawing's lines in parts of its width and height. */
export type Mark = { text?: string; strokes?: [number, number][][]; aspect?: number };
export type Signed = { signature?: Mark; initials?: Mark; texts?: Record<string, string>; date?: string };
type Who = { displayName: string; emailAddress: string; me: boolean; permissionId: string };
export type Signer = {
  label: string;
  status: "PENDING" | "SIGNED" | "DECLINED";
  me: boolean;
  pendingInvite: boolean;
  user: Who;
  /** Their share of the file, by which whoever asked copies their link. */
  leafenPermissionId?: string;
  name?: string;
  signedTime?: string;
  signed?: Signed;
};
export type LogKind = "REQUESTED" | "SIGNED" | "DECLINED" | "CANCELED" | "COMPLETED" | "REMINDED";
export type Signature = {
  fileId: string;
  status: "NONE" | "PENDING" | "SIGNED" | "COMPLETED" | "DECLINED" | "CANCELED";
  places: Places;
  requester?: Who;
  message?: string;
  signers?: Signer[];
  log?: { time: string; kind: LogKind; user?: Who }[];
  capabilities: { allowed?: boolean; canRequest: boolean; canSavePlaces: boolean; canSign?: boolean; canDecline?: boolean; canCancel?: boolean };
};

export const SIGNERS_MOST = 10;
export const FIELDS_MOST = 200;

async function call<T>(id: string, method: string, does = "", body?: unknown): Promise<T> {
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}/signature${does}`, {
    method, headers: body === undefined ? undefined : { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body),
  });
  return answer<T>(response);
}

export type Asked = Places & {
  title: string; signerEmails: string[]; message: string; language: string; remind: boolean; leafenWarnOutside: boolean; sourceId?: string; sourceRevisionId?: string;
};

/** What a PDF's address asks its window to begin with: asking for signatures, or how those asked stand. */
export const ASK_SIGNATURES = "requestEsignature";
export const VIEW_SIGNATURES = "viewEsignature";

export const signaturesApi = {
  get: (id: string) => call<Signature>(id, "GET"),
  savePlaces: (id: string, places: Places) => call<Signature>(id, "PUT", "", places),
  request: (id: string, asked: Asked) => call<Signature>(id, "POST", ":request", { ...asked, zoneMinutes: zone(), titlePicture: pictureOf(asked.title) }),
  sign: (id: string, given: { name: string; signature?: Mark; initials?: Mark; texts: Record<string, string> }) => {
    const pictures: Record<string, string> = {};
    for (const text of [given.name, given.signature?.text, given.initials?.text, ...Object.values(given.texts)]) {
      const words = text?.trim().replace(/\s+/gu, " ");
      const picture = words && pictureOf(words);
      if (words && picture) pictures[words] = picture;
    }
    return call<Signature>(id, "POST", ":sign", { ...given, pictures, zoneMinutes: zone() });
  },
  decline: (id: string) => call<Signature>(id, "POST", ":decline", {}),
  cancel: (id: string) => call<Signature>(id, "POST", ":cancel", {}),
};

/** This computer's minutes ahead of UTC. */
const zone = () => -new Date().getTimezoneOffset();

/**
 * A text as a PNG, in base64, for the signed PDF where its own letters lack
 * one of the text's — a rarer character, an emoji; nothing for a text of
 * Korean, Latin and kana, which it has.
 */
export function pictureOf(text: string): string | undefined {
  if (/^[ -~ -ÿ가-힣぀-ヿ]*$/u.test(text)) return undefined;
  const size = 64;
  const canvas = document.createElement("canvas");
  const pen = canvas.getContext("2d");
  if (!pen) return undefined;
  const face = `${size}px "Leafen UI", "Noto Sans KR", sans-serif`;
  pen.font = face;
  canvas.width = Math.min(4000, Math.ceil(pen.measureText(text).width) + 4);
  canvas.height = Math.ceil(size * 1.45);
  pen.font = face;
  pen.textBaseline = "alphabetic";
  pen.fillStyle = getComputedStyle(document.documentElement).getPropertyValue("--signed-ink") || "black";
  pen.fillText(text, 2, size * 1.12);
  return canvas.toDataURL("image/png").split(",")[1];
}

/** A signer's colour, the same on every page as the paper is. */
export const colourOf = (signer: number): string => `var(--signer-${(signer % SIGNERS_MOST) + 1})`;

/** The page the fields of a place are set on, 130 by 31 at a page 800 wide, as the original's. */
export const FIELD_SIZE = { width: 130, height: 31 };
