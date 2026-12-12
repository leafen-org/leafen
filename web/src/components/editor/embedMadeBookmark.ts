import { deviceValue, storeDeviceValue } from "@/lib/browserStorage";
import { appToastStack } from "@/lib/productToast";
import { blockItemText } from "./blockItemText";
import { embedLinkMakesBookmark } from "./embedServices";

// How many times this browser has told that an embed's link became a bookmark.
const TOLD_KEY = "leafen:embed-made-bookmark-told";
const TOLD_AT_MOST = 3;

/**
 * Whether a link given as an embed becomes a bookmark instead
 * (embedLinkMakesBookmark), told at the bottom when it does — the first three
 * times on this browser, then no more: a state kept on the device goes from
 * none through "displayed once" and "displayed twice" to "do not prompt",
 * the notice shown at each step but the last. Asked once, as the link is
 * taken.
 */
export function embedBecomesBookmark(raw: string, serviceId?: unknown) {
  if (!embedLinkMakesBookmark(raw, serviceId)) return false;
  const told = Number.parseInt(deviceValue(TOLD_KEY) ?? "", 10) || 0;
  if (told < TOLD_AT_MOST) {
    storeDeviceValue(TOLD_KEY, String(told + 1));
    appToastStack()?.notify(blockItemText("embed.madeBookmark"));
  }
  return true;
}
