import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
import type { TFunction } from "i18next";
import type { TakeLinkSubmission } from "../../../../shared-web/src/bringInWire.generated";

// What is put in someone's repository, and in the list's, to have what a link gives reviewed (internal/app/take_links_submission.go).
// The pictures are this window's alone: only their digests and addresses go in the line, and no picture is sent anywhere.

export const LIST_REPOSITORY = "leafen-org/apps";
/** The licenses offered by a sentence each; any other goes by its SPDX name. */
export const LICENSES = ["CC-BY-4.0", "CC0-1.0", "MIT"] as const;
export const PICTURES_MOST = 5;
const PICTURE_BYTES = 2 * 1024 * 1024;

export type SubmittedPicture = { name: string; file: File; sha256: string };

/** What a picture is by its first bytes, "" for none the list takes. */
function pictureEnding(head: Uint8Array): "png" | "jpg" | "webp" | "" {
  const starts = (...bytes: number[]) => bytes.every((byte, at) => head[at] === byte);
  if (starts(0x89, 0x50, 0x4e, 0x47)) return "png";
  if (starts(0xff, 0xd8, 0xff)) return "jpg";
  return starts(0x52, 0x49, 0x46, 0x46) && String.fromCharCode(...head.slice(8, 12)) === "WEBP" ? "webp" : "";
}

/** A picture chosen here, with its digest; null for one the list doesn't take. */
export async function pictureOf(file: File): Promise<Omit<SubmittedPicture, "name"> & { ending: string } | null> {
  if (file.size === 0 || file.size > PICTURE_BYTES) return null;
  const bytes = new Uint8Array(await file.arrayBuffer()), ending = pictureEnding(bytes);
  return ending ? { file, ending, sha256: bytesToHex(sha256(bytes)) } : null;
}

type Line = { repo: string; tag: string; file: string; sha256: string; license: string; pictures?: { url: string; bytes: number; sha256: string }[] };

/** The words of one of the files, "" for none. */
export const textAt = (submission: TakeLinkSubmission, path: string) => submission.files.find((file) => file.path === path)?.text ?? "";

/** The line for the list, its pictures at the addresses they have once they are in the repository at its release. */
export function lineOf(submission: TakeLinkSubmission, pictures: readonly SubmittedPicture[]): string {
  const line = JSON.parse(textAt(submission, "list/shared.json")) as Line;
  if (pictures.length) {
    line.pictures = pictures.map(({ name, file, sha256: digest }) => ({ url: `https://raw.githubusercontent.com/${line.repo}/${line.tag}/${name}`, bytes: file.size, sha256: digest }));
  }
  return JSON.stringify(line, null, 2);
}

/** A text between fences longer than any in it, so that nothing in it ends them. */
function fenced(text: string): string {
  const longest = Math.max(2, ...[...text.matchAll(/`+/gu)].map(([ticks]) => ticks.length)), fence = "`".repeat(longest + 1);
  return `${fence}\n${text.replace(/\n+$/u, "")}\n${fence}`;
}

/** All an agent needs to ask for the list, in its person's language: what was made, the steps, and the words of each file as they are. */
export function agentWords(submission: TakeLinkSubmission, pictures: readonly SubmittedPicture[], steps: readonly string[], t: TFunction<"sharedList">): string {
  const asks = (name: string, values: Record<string, string> = {}) => t(`submit.asks.${name}`, values);
  const put = (path: string) => `${asks("put", { path })}\n${fenced(textAt(submission, `repository/${path}`))}`;
  // The words of any other license aren't here: the file made for it only says where they are.
  const { license } = JSON.parse(textAt(submission, "list/shared.json")) as Line, here = LICENSES.some((name) => name === license);
  return [
    asks("begin"), asks("share", submission.share), ...(pictures.length ? [asks("pictures", { names: pictures.map(({ name }) => name).join(", ") })] : []), asks("account"),
    `${asks("steps")}\n${steps.map((step, at) => `${at + 1}. ${step}`).join("\n")}`,
    put("README.md"), here ? put("LICENSE") : asks("license", { name: license, address: `https://spdx.org/licenses/${license}.html` }),
    `${asks("line", { list: LIST_REPOSITORY })}\n${fenced(lineOf(submission, pictures))}`,
    `${asks("pull")}\n${fenced(textAt(submission, "list/pull-request.md"))}`,
    asks("end"),
  ].join("\n\n");
}
