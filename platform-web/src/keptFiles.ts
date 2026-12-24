// An app's screen opens with what this browser kept of what it read before
// (shared-web appFilesHanded.ts), and what it reads is kept for the next
// time, by the app's slug.
import { handsKept, KEPT_NAME, type Takes } from "@leafen/shared-web/appFilesHanded";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import type { ScreenFiles } from "./whole";

type Opening = {
  slug: string;
  /** The package installed now. */
  digest?: string;
  /** Where the screen opens for this person. */
  address: string;
  files: ScreenFiles;
  /** Says something to the screen. */
  say: (message: object) => void;
};

/** Opens an app's screen in its frame, not in the page yet, with what is kept for it, and keeps what it reads. */
export function openWithKept(frame: HTMLIFrameElement, { slug, digest, address, files, say }: Opening): { takes: Takes } {
  const { kept, takes } = handsKept({ app: slug, digest, address, folder: serverPath(files.folder), sizes: async () => files.sizes, say });
  if (kept) frame.name = `${KEPT_NAME} ${frame.name}`.trim();
  frame.src = address;
  return { takes };
}
