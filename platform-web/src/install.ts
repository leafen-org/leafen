// An installed app as an app of its own on the person's computer — its own
// icon in the Dock or the taskbar, its own window —, as each of Leafen's
// services is: the app's page names the app's manifest, which carries the
// person's ticket (internal/platform/homescreen.go), and the browser installs
// it from that by its own means — Chrome's and Edge's install in the address
// bar, Safari's File › Add to Dock, a phone's Add to Home Screen. Leafen
// offers no install of its own.

/** Names the app's manifest and icon in the page, for the browser to install it by, and the icon its tab shows, as a service's tab shows its own. */
export function nameApp(manifest: string, icon: string): void {
  const named: [string, string][] = [["manifest", manifest], ["apple-touch-icon", icon], ["icon", icon]];
  for (const [rel, href] of named) {
    let link = document.head.querySelector<HTMLLinkElement>(`link[rel="${rel}"]`);
    if (!link) {
      link = document.createElement("link");
      link.rel = rel;
      document.head.append(link);
    }
    link.href = href;
  }
}
