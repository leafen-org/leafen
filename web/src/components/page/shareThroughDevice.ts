import { phoneScreen } from "@/lib/screenKind";

/**
 * A phone's share sheet hands its link to the device's own share window
 * (Web Share), where the person picks the app or person it goes to; a
 * wider screen, or a browser with no such window, copies it.
 */
export function sharesThroughDevice(): boolean {
  return phoneScreen() && typeof navigator !== "undefined" && typeof navigator.share === "function";
}

/**
 * Hands the link to the device's share window. True once it opened — the
 * person closing it unsent included; false where the browser refused it, so
 * the link is copied instead.
 */
export async function shareThroughDevice(url: string): Promise<boolean> {
  try {
    await navigator.share({ url });
    return true;
  } catch (error) {
    return error instanceof DOMException && error.name === "AbortError";
  }
}
