import { isPhoneApp } from "./packagedOrigins";

/**
 * Hands text to the device's share sheet, for the person to send on: the
 * phone app's own (desktop/share_sheet.go — Android's window has no share of
 * its own, and the iPhone's wants the press itself, which a wait has let
 * go), else the browser's. Resolves true once the sheet opened (closed
 * unshared too), false where there is none, for the caller to copy instead.
 */
export async function shareText(text: string): Promise<boolean> {
  if (isPhoneApp()) {
    try {
      const { Call } = await import("@wailsio/runtime");
      await Call.ByName("main.ShareSheet.Text", text);
      return true;
    } catch {
      // An app without the sheet goes on to the browser's.
    }
  }
  if (typeof navigator === "undefined" || typeof navigator.share !== "function") return false;
  try {
    await navigator.share({ text });
    return true;
  } catch (failure) {
    return failure instanceof DOMException && failure.name === "AbortError";
  }
}

/** Whether this window has a share sheet to hand text to (shareText). */
export function shareSheetHere(): boolean {
  return isPhoneApp() || (typeof navigator !== "undefined" && typeof navigator.share === "function");
}
