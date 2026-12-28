import { appleTouchDevice, holdAppleScale } from "../../../shared-web/src/appleTouch";

export { appleTouchDevice };

/**
 * The viewport's keys that depend on the browser, added as the app starts to
 * the plain width and scale index.html gives every browser.
 *
 * A soft keyboard makes the window shorter where the browser can (Android's
 * Chrome, Firefox), as an app's window: interactive-widget=resizes-content.
 * The page under the top bar takes what is left and scrolls to its line
 * there. Laid over the page instead, the keyboard showed a line it covered by
 * sliding the whole window up, the top bar out of sight (by
 * 168px). Only the engines that know the key are given it (knowsInteractiveWidget):
 * WebKit — every browser on an iPhone or iPad, the Mac's Safari, the Mac
 * app's window — said in the console each time a page opened that it doesn't
 * (on an iPhone and on the Mac); on a touch screen there
 * phoneWindowHold.ts keeps the window still instead.
 *
 * On an iPhone and an iPad the scale is held at one (shared-web appleTouch.ts).
 */
export function settleViewportKeys() {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="viewport"]');
  if (!meta) return;
  holdAppleScale();
  if (knowsInteractiveWidget() && !meta.content.includes("interactive-widget")) meta.content += ", interactive-widget=resizes-content";
}

/**
 * Whether the viewport's interactive-widget key is one the engine knows:
 * Chromium's (Chrome, Edge, Android's and Windows' web views) and Firefox's,
 * not WebKit's. Chromium names itself after WebKit too, so WebKit is the one
 * whose agent says AppleWebKit without Chrome (an iPhone's Chrome says CriOS,
 * its Firefox FxiOS: both WebKit).
 */
export function knowsInteractiveWidget() {
  if (typeof navigator === "undefined") return false;
  const agent = navigator.userAgent;
  return !/AppleWebKit\//u.test(agent) || /(Chrome|Chromium)\//u.test(agent);
}
