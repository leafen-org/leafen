// A PDF's electronic signatures, by the drive's API (files/{id}/signature):
// the fields to sign it was given, the request it is of, and what each signer
// gives.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer } from "../refusals";
import type {
  Signature, SignatureAsk, SignatureField, SignatureGiven, SignatureLogEntry, SignatureMark, SignaturePlaces, SignatureRect, SignatureSigned, SignatureSigner,
} from "../signaturesWire.generated";

export type FieldType = SignatureField["type"];
/** In parts of a page as it is shown, from its top left. */
export type Rect = SignatureRect;
export type SignField = SignatureField;
export type Places = SignaturePlaces;
/** A signature: words, or a drawing's lines in parts of its width and height. */
export type Mark = SignatureMark;
export type Signed = SignatureSigned;
export type Signer = SignatureSigner;
export type LogKind = SignatureLogEntry["kind"];
export type { Signature };

export const SIGNERS_MOST = 10;
export const FIELDS_MOST = 200;

async function call<T>(id: string, method: string, does = "", body?: unknown): Promise<T> {
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}/signature${does}`, {
    method, headers: body === undefined ? undefined : { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body),
  });
  return answer<T>(response);
}

/** A request as the screen asks it: its title's picture and the computer's zone are put in as it goes. */
export type Asked = Omit<SignatureAsk, "zoneMinutes" | "titlePicture">;

/** What a PDF's address asks its window to begin with: asking for signatures, or how those asked stand. */
export const ASK_SIGNATURES = "requestEsignature";
export const VIEW_SIGNATURES = "viewEsignature";

export const signaturesApi = {
  get: (id: string) => call<Signature>(id, "GET"),
  savePlaces: (id: string, places: Places) => call<Signature>(id, "PUT", "", places satisfies SignaturePlaces),
  request: (id: string, asked: Asked) =>
    call<Signature>(id, "POST", ":request", { ...asked, zoneMinutes: zone(), titlePicture: pictureOf(asked.title) } satisfies SignatureAsk),
  sign: (id: string, given: Omit<SignatureGiven, "pictures" | "zoneMinutes">) => {
    const pictures: Record<string, string> = {};
    for (const text of [given.name, given.signature?.text, given.initials?.text, ...Object.values(given.texts)]) {
      const words = text?.trim().replace(/\s+/gu, " ");
      const picture = words && pictureOf(words);
      if (words && picture) pictures[words] = picture;
    }
    return call<Signature>(id, "POST", ":sign", { ...given, pictures, zoneMinutes: zone() } satisfies SignatureGiven);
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
