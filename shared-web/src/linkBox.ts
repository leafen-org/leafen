// The small box a link shows where it stands: where it leads, pressed to go there, and a button for each thing that
// can be done with it. What shows a file only to read has it copy the address (linkBoxes.ts); the office's editors have
// the link changed and taken away too (its menus/links/usePressedLinks.ts). It is drawn without any screen's own parts,
// as the office, the drive's preview, the messenger's window and the pages all show it, in the colours each of them
// names for its small cards (copyText.ts). It stands over all else on the page, as a dialog does, and goes as its
// place does.

/** What is done with a link by a button of its box. */
export type LinkBoxLine = {
  name: string; label: string; icon: string; press: () => unknown;
  /** What the button says a while once it did it. */
  done?: string;
  /** The box goes as it is pressed. */
  closes?: true;
};
/** Where it leads is its words alone where it may be neither opened nor gone to. */
export type LinkShown = {
  /** Where it leads, in words. */
  words: string; icon: string;
  /** An address that opens beside what is read: one linkOut.ts let through alone. */
  href?: string;
  /** What goes there, for a place in the file itself. */
  go?: () => void;
  lines: LinkBoxLine[];
};
export type LinkBox = { readonly box: HTMLElement; /** Stands it by the link as that has moved; null, out of sight, closes it. */ stand: (at: DOMRect | null) => void; close: () => void };

// Phosphor's own, as the services' icons are (shared-web icons.tsx), in what draws without React.
export const linkIcons = {
  web: "M128,24h0A104,104,0,1,0,232,128,104.12,104.12,0,0,0,128,24Zm88,104a87.61,87.61,0,0,1-3.33,24H174.16a157.44,157.44,0,0,0,0-48h38.51"
    + "A87.61,87.61,0,0,1,216,128ZM102,168H154a115.11,115.11,0,0,1-26,45A115.27,115.27,0,0,1,102,168Zm-3.9-16a140.84,140.84,0,0,1,0-48h59.88"
    + "a140.84,140.84,0,0,1,0,48ZM40,128a87.61,87.61,0,0,1,3.33-24H81.84a157.44,157.44,0,0,0,0,48H43.33A87.61,87.61,0,0,1,40,128ZM154,88H102"
    + "a115.11,115.11,0,0,1,26-45A115.27,115.27,0,0,1,154,88Zm52.33,0H170.71a135.28,135.28,0,0,0-22.3-45.6A88.29,88.29,0,0,1,206.37,88Z"
    + "M107.59,42.4A135.28,135.28,0,0,0,85.29,88H49.63A88.29,88.29,0,0,1,107.59,42.4ZM49.63,168H85.29a135.28,135.28,0,0,0,22.3,45.6"
    + "A88.29,88.29,0,0,1,49.63,168Zm98.78,45.6a135.28,135.28,0,0,0,22.3-45.6h35.66A88.29,88.29,0,0,1,148.41,213.6Z",
  mail: "M224,48H32a8,8,0,0,0-8,8V192a16,16,0,0,0,16,16H216a16,16,0,0,0,16-16V56A8,8,0,0,0,224,48ZM203.43,64,128,133.15,52.57,64Z"
    + "M216,192H40V74.19l82.59,75.71a8,8,0,0,0,10.82,0L216,74.19V192Z",
  sheet: "M224,48H32a8,8,0,0,0-8,8V192a16,16,0,0,0,16,16H216a16,16,0,0,0,16-16V56A8,8,0,0,0,224,48ZM40,112H80v32H40Zm56,0H216v32H96Z"
    + "M216,64V96H40V64ZM40,160H80v32H40Zm176,32H96V160H216v32Z",
  copy: "M216,32H88a8,8,0,0,0-8,8V80H40a8,8,0,0,0-8,8V216a8,8,0,0,0,8,8H168a8,8,0,0,0,8-8V176h40a8,8,0,0,0,8-8V40A8,8,0,0,0,216,32Z"
    + "M160,208H48V96H160Zm48-48H176V88a8,8,0,0,0-8-8H96V48H208Z",
  edit: "M227.31,73.37,182.63,28.68a16,16,0,0,0-22.63,0L36.69,152A15.86,15.86,0,0,0,32,163.31V208a16,16,0,0,0,16,16H92.69A15.86,15.86,0,0,0,104,219.31L227.31,96"
    + "a16,16,0,0,0,0-22.63ZM92.69,208H48V163.31l88-88L180.69,120ZM192,108.68,147.31,64l24-24L216,84.68Z",
  remove: "M198.63,57.37a32,32,0,0,0-45.19-.06L141.79,69.52a8,8,0,0,1-11.58-11l11.72-12.29a1.59,1.59,0,0,1,.13-.13,48,48,0,0,1,67.88,67.88,1.59,1.59,0,0,1-.13.13"
    + "l-12.29,11.72a8,8,0,0,1-11-11.58l12.21-11.65A32,32,0,0,0,198.63,57.37ZM114.21,186.48l-11.65,12.21a32,32,0,0,1-45.25-45.25l12.21-11.65a8,8,0,0,0-11-11.58"
    + "L46.19,141.93a1.59,1.59,0,0,0-.13.13,48,48,0,0,0,67.88,67.88,1.59,1.59,0,0,0,.13-.13l11.72-12.29a8,8,0,1,0-11.58-11ZM216,152H192a8,8,0,0,0,0,16h24a8,8,0,0,0,0-16Z"
    + "M40,104H64a8,8,0,0,0,0-16H40a8,8,0,0,0,0,16Zm120,80a8,8,0,0,0-8,8v24a8,8,0,0,0,16,0V192A8,8,0,0,0,160,184ZM96,72a8,8,0,0,0,8-8V40a8,8,0,0,0-16,0V64A8,8,0,0,0,96,72Z",
  place: "M184,32H72A16,16,0,0,0,56,48V224a8,8,0,0,0,12.24,6.78L128,193.43l59.77,37.35A8,8,0,0,0,200,224V48A16,16,0,0,0,184,32Zm0,177.57-51.77-32.35a8,8,0,0,0-8.48,0L72,209.57V48H184Z",
  slide: "M216,40H136V24a8,8,0,0,0-16,0V40H40A16,16,0,0,0,24,56V176a16,16,0,0,0,16,16H79.36L57.75,219a8,8,0,0,0,12.5,10l29.59-37h56.32l29.59,37a8,8,0,1,0,12.5-10"
    + "l-21.61-27H216a16,16,0,0,0,16-16V56A16,16,0,0,0,216,40Zm0,136H40V56H216V176ZM104,120v24a8,8,0,0,1-16,0V120a8,8,0,0,1,16,0Zm32-16v40a8,8,0,0,1-16,0V104"
    + "a8,8,0,0,1,16,0Zm32-16v56a8,8,0,0,1-16,0V88a8,8,0,0,1,16,0Z",
  done: "M229.66,77.66l-128,128a8,8,0,0,1-11.32,0l-56-56a8,8,0,0,1,11.32-11.32L96,188.69,218.34,66.34a8,8,0,0,1,11.32,11.32Z",
};

// Wide enough to tell most addresses by, and as tall as one that shows an address alone.
const looks = `
.link-leads { position: fixed; inset: auto; z-index: 2147483000; display: flex; align-items: center; box-sizing: border-box; width: min(324px, 100vw - 16px); min-height: 53px;
  margin: 0; border: 0; border-radius: 12px; padding-block: 8px; padding-inline: 16px 8px; background: var(--copy-by-hand-card, Canvas); color: var(--copy-by-hand-text, CanvasText);
  box-shadow: var(--copy-by-hand-shadow, 0 1px 4px GrayText); font-size: 14px; line-height: 20px; text-align: start; cursor: default; }
.link-leads svg { flex: none; fill: currentColor; }
.link-leads > svg { color: var(--copy-by-hand-hint, GrayText); }
.link-leads-to { flex: 1; min-width: 0; overflow: hidden; margin-inline: 12px 8px; border: 0; padding: 0; background: none; color: var(--accent, var(--m-link, LinkText));
  font: inherit; font-weight: 500; text-align: start; text-decoration: none; text-overflow: ellipsis; white-space: nowrap; cursor: pointer; }
.link-leads-to:hover { text-decoration: underline; }
span.link-leads-to { color: inherit; text-decoration: none; cursor: default; }
.link-leads-line { flex: none; display: grid; place-items: center; width: 36px; height: 36px; border: 0; border-radius: 50%; padding: 0; background: none; color: inherit; cursor: pointer; }
.link-leads-line:hover { background: color-mix(in srgb, currentColor 8%, transparent); }
.link-leads :is(a, button):focus-visible { outline: 2px solid var(--accent, var(--m-link, LinkText)); outline-offset: 1px; }
@media print { .link-leads { display: none; } }
`;
function wearLooks(): void {
  const id = "leafen-link-leads";
  if (!document.getElementById(id)) document.head.append(Object.assign(document.createElement("style"), { id, textContent: looks }));
}

function picture(path: string, size: number): SVGSVGElement {
  const [svg, drawn] = [document.createElementNS("http://www.w3.org/2000/svg", "svg"), document.createElementNS("http://www.w3.org/2000/svg", "path")];
  for (const [name, value] of Object.entries({ viewBox: "0 0 256 256", width: String(size), height: String(size), "aria-hidden": "true" })) svg.setAttribute(name, value);
  drawn.setAttribute("d", path);
  svg.append(drawn);
  return svg;
}

// How far in from the start of the link's words the box stands, and from the window's edges at least.
const inFrom = 12;
const edge = 8;

/** Shows a link's box in `host`, under the words at `at` (over them where there is no room under), `from` how far in from their start. */
export function showLinkBox(host: HTMLElement, at: DOMRect, link: LinkShown, onClosed?: () => void, from = inFrom): LinkBox {
  wearLooks();
  const box = document.createElement("div");
  box.className = "link-leads";
  // It reads as the screen does, whatever way the file round it does.
  box.dir = getComputedStyle(document.documentElement).direction;
  box.setAttribute("role", "group");
  box.setAttribute("aria-label", link.words);
  const to = document.createElement(link.href ? "a" : link.go ? "button" : "span");
  to.className = "link-leads-to";
  to.textContent = to.title = link.words;
  if (to instanceof HTMLAnchorElement) Object.assign(to, { href: link.href, target: "_blank", rel: "noopener noreferrer" });
  else if (to instanceof HTMLButtonElement) to.type = "button";
  const buttons = link.lines.map((line) => {
    const button = Object.assign(document.createElement("button"), { type: "button", className: "link-leads-line", title: line.label });
    button.dataset.line = line.name;
    button.setAttribute("aria-label", line.label);
    button.append(picture(line.icon, 20));
    button.addEventListener("click", () => {
      if (line.closes) close();
      void Promise.resolve(line.press()).then((did) => {
        if (did === false || !line.done || !button.isConnected) return;
        button.title = line.done;
        button.setAttribute("aria-label", line.done);
        button.replaceChildren(picture(linkIcons.done, 20));
      });
    });
    return button;
  });
  box.append(picture(link.icon, 16), to, ...buttons);
  // Over all the page's own layers, where a browser has one for it.
  box.setAttribute("popover", "manual");
  host.append(box);
  box.showPopover?.();
  let closed = false;
  const close = () => {
    if (closed) return;
    closed = true;
    box.remove();
    onClosed?.();
  };
  if (link.href || link.go) {
    to.addEventListener("click", () => {
      link.go?.();
      close();
    });
  }
  const stand = (now: DOMRect | null) => {
    if (closed || !now) return close();
    const [wide, tall] = [box.offsetWidth, box.offsetHeight];
    const turned = box.dir === "rtl";
    const start = turned ? window.innerWidth - now.right + from : now.left + from;
    const under = now.bottom + tall + edge <= window.innerHeight;
    box.style.insetInlineStart = `${Math.max(edge, Math.min(start, window.innerWidth - wide - edge))}px`;
    box.style.insetBlockStart = `${Math.max(edge, under ? now.bottom : now.top - tall)}px`;
  };
  stand(at);
  return { box, stand, close };
}
