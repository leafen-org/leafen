// A service added to a phone's home screen or installed from a browser goes
// by its name in the person's language. A browser that installs it reads the
// web app manifest the page names; an iPhone's Safari reads the page as it
// first came, its title below and the manifest it named then, whatever a
// script changed since. So the build writes the names in every language the
// manifests are made in into the page (installedAppTitle), the server gives
// the page with the one the browser asks for (internal/webscreens
// installed_app.go), and a screen turns to its person's language as it opens
// (nameInstalledApp).

/** The names an installed service's manifests give it, short as under an icon. */
export type InstalledAppNames = Record<"en" | "ko", { shortName: string }>;

const TITLE = "apple-mobile-web-app-title";

/** The head's title for a home screen, each language's name beside the one it starts with. */
export function installedAppTitle(names: InstalledAppNames): { tag: "meta"; attrs: Record<string, string>; injectTo: "head" } {
  return { tag: "meta", attrs: { name: TITLE, content: names.en.shortName, "data-en": names.en.shortName, "data-ko": names.ko.shortName }, injectTo: "head" };
}

/** Names the page's installed app in a screen's language: its manifest's, and the title a home screen takes. */
export function nameInstalledApp(language: string): void {
  const korean = language.split("-")[0] === "ko";
  const manifest = document.querySelector('link[rel="manifest"]');
  const href = manifest?.getAttribute("href");
  if (manifest && href) manifest.setAttribute("href", href.replace(/manifest(\.ko)?\.webmanifest/u, korean ? "manifest.ko.webmanifest" : "manifest.webmanifest"));
  const title = document.querySelector<HTMLMetaElement>(`meta[name="${TITLE}"]`);
  const name = korean ? title?.dataset.ko : title?.dataset.en;
  if (title && name) title.content = name;
}
