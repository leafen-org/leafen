/**
 * Tells the app each time this tab's page has drawn after coming into view.
 * On Windows the page a pressed tab shows goes over the page it takes the
 * place of, which stays under it till it has drawn
 * (desktop/window_tabs_windows_behind.go): hidden at once, the window stood a
 * frame blank in the pages' ground first.
 * The second frame after the page comes into view is one it has drawn.
 */
export function tellPaintedOnShow(): void {
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState !== "visible") return;
    window.requestAnimationFrame(() => window.requestAnimationFrame(() => {
      void import("@wailsio/runtime")
        .then(({ Call }) => Call.ByName("main.WindowTabs.Painted"))
        .catch(() => undefined);
    }));
  });
}
