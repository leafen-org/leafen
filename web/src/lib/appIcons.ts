// The app's own icon and touch icon by the addresses the page head names
// them, which the build marks with each picture's bytes, so a browser that
// kept an older picture for an address asks again once the picture changes
// (scripts/app-icon-addresses.mjs). Anything that names one of them again —
// the window's icon put back after a page's own, the home screen's icon —
// uses these, never the bare file: the bare address is one a browser may
// still keep an older picture for.
declare const __LEAFEN_APP_ICONS__: { favicon: string; touchIcon: string } | undefined;

const built = typeof __LEAFEN_APP_ICONS__ === "undefined" ? undefined : __LEAFEN_APP_ICONS__;

/** The app's own mark as the window's icon. */
export const APP_FAVICON_HREF = built?.favicon ?? "/favicon.ico";

/** The app's own icon for a home screen and a share sheet. */
export const APP_TOUCH_ICON_HREF = built?.touchIcon ?? "/apple-touch-icon.png";
