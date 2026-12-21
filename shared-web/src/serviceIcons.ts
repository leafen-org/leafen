// The services' own icons — the pages', the messenger's, the drive's and the
// office's: one hand-drawn tile each, kept at every size a screen draws it
// and served by the server under /service-icons/ (web/public/service-icons/).
// Every screen that shows a service by its icon — the start screen's grid,
// the server management page's lines, a service's tab and home-screen icon,
// its install manifest — takes the picture's address from here, so a service
// looks the same wherever it stands. Leafen's own mark is not one of them: it
// stays the app's, the site's and the head of the start screen.
//
// The files, for each service:
//   <service>-<px>.png           the rounded tile, its corners clear, at each
//                                of serviceIconSizes; at 48 px and under the
//                                lines are drawn heavier, and at 32 and under
//                                the tile is cut closer to the drawing, so a
//                                tab's icon stays a drawing, not a smudge;
//   <service>-touch-180.png      the square without corners, for a phone's
//                                home screen, which rounds it itself;
//   <service>-maskable-<px>.png  the square without corners with the drawing
//                                inside the middle circle a launcher may cut
//                                to, at 192 and 512.

/** A service Leafen makes, by the name its icon's files carry. */
export type LeafenService = "pages" | "messenger" | "drive" | "office";

/** The sizes, in pixels, each service's rounded tile is kept at. */
export const serviceIconSizes = [16, 32, 48, 64, 96, 128, 192, 256, 512] as const;

const folder = "/service-icons/";

/** The kept size a picture drawn at `px` pixels takes: the smallest not under it, else the largest. */
function keptSize(px: number): number {
  return serviceIconSizes.find((size) => size >= px) ?? serviceIconSizes[serviceIconSizes.length - 1];
}

/** The address of a service's rounded tile for `px` pixels. */
export function serviceIconUrl(service: LeafenService, px: number): string {
  return `${folder}${service}-${keptSize(px)}.png`;
}

/**
 * The pictures for an icon drawn `size` CSS pixels wide, as an img's srcset:
 * its size, and twice it for a screen of twice the pixels.
 */
export function serviceIconSrcSet(service: LeafenService, size: number): string {
  return `${serviceIconUrl(service, size)} 1x, ${serviceIconUrl(service, size * 2)} 2x`;
}

/** A link a service's page names in its head: the tab's icon, or a phone's home-screen one. */
export type ServiceIconLink = { rel: "icon" | "apple-touch-icon"; href: string; sizes: string; type: "image/png" };

/** The tab's icon at 16, 32 and 48 pixels, the last for a screen of over twice the pixels, and the home screen's: the links a service's page names in its head. */
export function serviceFaviconLinks(service: LeafenService): ServiceIconLink[] {
  return [
    ...[16, 32, 48].map((px): ServiceIconLink => ({ rel: "icon", type: "image/png", sizes: `${px}x${px}`, href: serviceIconUrl(service, px) })),
    { rel: "apple-touch-icon", type: "image/png", sizes: "180x180", href: `${folder}${service}-touch-180.png` },
  ];
}

/** An icon of a web app manifest. */
export type ServiceManifestIcon = { src: string; sizes: string; type: "image/png"; purpose: "any" | "maskable" };

/**
 * A service's install manifest's icons: its rounded tile at 192 and 512
 * pixels, and the square a launcher cuts to its own shape at the same two.
 */
export function serviceManifestIcons(service: LeafenService): ServiceManifestIcon[] {
  return [192, 512].flatMap((px): ServiceManifestIcon[] => [
    { src: serviceIconUrl(service, px), sizes: `${px}x${px}`, type: "image/png", purpose: "any" },
    { src: `${folder}${service}-maskable-${px}.png`, sizes: `${px}x${px}`, type: "image/png", purpose: "maskable" },
  ]);
}
