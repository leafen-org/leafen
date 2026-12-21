import { pictureShownAt } from "@/lib/outsidePictures";
import { safeExternalPresentationImage } from "./pagePresentation";

/**
 * The picture a link pasted or typed in the icon picker's "업로드" tab
 * stands for, once a picture has really been read from it; null for words
 * that are no web address (`javascript:` and the like) or an address no
 * picture comes from (a page that isn't one, a host that doesn't answer).
 * The tab says so in red and keeps "저장" off for all three; taken
 * unread, such a link drew a broken preview and saved an icon no one could
 * see. An abort ends the reading with no answer.
 */
export async function readImageLink(text: string, signal: AbortSignal): Promise<string | null> {
  const link = safeExternalPresentationImage(text.trim());
  if (!link || signal.aborted) return null;
  const shown = await pictureShownAt(link, signal);
  if (!shown || signal.aborted) return null;
  return new Promise((resolve) => {
    const image = new Image();
    const settle = (read: boolean) => {
      image.onload = image.onerror = null;
      signal.removeEventListener("abort", stop);
      resolve(read && image.naturalWidth > 0 ? link : null);
    };
    const stop = () => {
      settle(false);
      image.src = "";
    };
    image.onload = () => settle(true);
    image.onerror = () => settle(false);
    signal.addEventListener("abort", stop, { once: true });
    image.src = shown;
  });
}
