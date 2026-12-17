import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

// The page head names the app's icon and touch icon by addresses that change
// with their pictures. A browser keeps the picture it took for an icon's
// address: Chrome's favicon store hands every page naming that address the
// picture it kept, without asking the server, until days have passed or the
// tab is reloaded, so a new picture at the same address left the old one in
// the tabs, bookmarks and history of every browser that had opened Leafen.
// Each address carries a mark made from its file's bytes (?v=…): a changed
// picture is an address the browser has never seen and asks for, and an
// unchanged one keeps its address and the copy kept for it.
//
// The build writes the marked addresses into the page (index.html) and gives
// the app the same ones (__LEAFEN_APP_ICONS__, read by src/lib/appIcons.ts),
// which name them when they show the app's own icon again; the server reads
// the page's icon element for the pages it makes itself
// (internal/app/app_icon_link.go).

const ICONS = [
  { key: "favicon", file: "favicon.ico", link: '<link rel="icon" href="/favicon.ico" />' },
  { key: "touchIcon", file: "apple-touch-icon.png", link: '<link rel="apple-touch-icon" href="/apple-touch-icon.png" />' },
];

/** The app's icon addresses, each marked with its picture's bytes. */
export function appIconAddresses(webRoot) {
  const addresses = {};
  for (const icon of ICONS) {
    const mark = createHash("sha256").update(readFileSync(resolve(webRoot, "public", icon.file))).digest("hex").slice(0, 10);
    addresses[icon.key] = `/${icon.file}?v=${mark}`;
  }
  return addresses;
}

export function appIconAddressesPlugin(webRoot) {
  const addresses = appIconAddresses(webRoot);
  return {
    name: "leafen-app-icon-addresses",
    config() {
      return { define: { __LEAFEN_APP_ICONS__: JSON.stringify(addresses) } };
    },
    transformIndexHtml: {
      order: "pre",
      handler(html) {
        if (!html.includes('id="boot-screen"')) return html;
        let marked = html;
        for (const icon of ICONS) {
          if (!marked.includes(icon.link)) throw new Error(`app-icon-addresses: the page no longer reads ${icon.link}`);
          marked = marked.replace(icon.link, () => icon.link.replace(`"/${icon.file}"`, `"${addresses[icon.key]}"`));
        }
        return marked;
      },
    },
  };
}
