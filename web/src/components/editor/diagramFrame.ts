import { API_ROOT } from "@/apiTransport";
import { cleanDrawing } from "@/lib/cleanDrawing";
import { mendAppFilesRead } from "@/lib/failedAppFiles";
import { withLoadDeadline } from "@/lib/lazyScreen";
import { serverPath } from "@/lib/serverOrigin";
import type { DiagramTheme, DiagramWindow, DrawDiagram } from "./diagramDraw";
import drawAddress from "./diagramDraw?worker&url";

// A diagram reads nothing outside as its page is opened, whoever wrote its code: an address
// in it — a node's picture, an <img> in its words, a url() of its style — was asked by each
// reader's browser, and what was written into the address left with it. So it is drawn in a
// frame of its own, whose policy lets it read nothing but the pictures of this server the
// code names, and its SVG goes into the page without what would (lib/cleanDrawing.ts).
// The code stays as it was written.

/** This server's stored files, by their addresses (publicFileUrls.ts). */
const SERVER_FILE = /(?:https?:\/\/[^\s"'<>()/\\]+)?\/[^\s"'<>()?#\\]*\/files\/[^\s"'<>()/?#\\]+(?:\/[a-z-]+)?(?:\?[^\s"'<>()#\\]*)?/giu;

/** The address of a stored file of this server's, "" for any other: a route past the files may read what a query names. */
function serverFile(address: string) {
  let named: URL;
  const root = new URL(serverPath(API_ROOT), window.location.href);
  try {
    named = new URL(address, window.location.href);
  } catch {
    return "";
  }
  const route = named.pathname.slice(root.pathname.length);
  return named.origin === root.origin && named.pathname.startsWith(`${root.pathname}/`) && !named.username && !named.password
    && /^\/(?:public-content\/[^/]+\/[^/]+\/)?files\/[^/]+(?:\/[a-z-]+)?$/u.test(route) ? named.href : "";
}

/** What the frame's words are measured in: the page's own, as the diagram will stand in it. */
const INHERITED = ["direction", "font-family", "font-feature-settings", "font-kerning", "font-size", "font-style", "font-variant", "font-weight",
  "letter-spacing", "line-height", "overflow-wrap", "tab-size", "text-align", "text-indent", "text-rendering", "text-transform", "white-space",
  "word-break", "word-spacing"];

/** The page's own rules for a formula, which a diagram's words may hold. */
function diagramRule(rule: CSSRule) {
  if (rule instanceof CSSFontFaceRule) return rule.style.getPropertyValue("font-family").includes("KaTeX");
  return rule instanceof CSSStyleRule && /\.katex\b/u.test(rule.selectorText);
}

function diagramRules() {
  return [...document.styleSheets].flatMap((sheet) => {
    try {
      return [...sheet.cssRules].filter(diagramRule).map((rule) => rule.cssText);
    } catch {
      return []; // A style sheet of another site's, an extension's, which the page may not read.
    }
  }).join("");
}

/** The frame that draws, by the pictures of this server it may read: one for the diagrams that name none. */
let plain: Promise<HTMLIFrameElement> | null = null;

async function openFrame(pictures: string[]): Promise<HTMLIFrameElement> {
  const frame = document.createElement("iframe");
  frame.setAttribute("aria-hidden", "true");
  frame.tabIndex = -1;
  frame.dataset.diagramFrame = "";
  Object.assign(frame.style, { position: "fixed", inset: "0", width: "100%", height: "100%", border: "0", visibility: "hidden", pointerEvents: "none", zIndex: "-1" });
  // A policy names an address without its query. A font of the formulas' own small enough comes written in their rules (data:).
  const readable = ["data:", "blob:", ...pictures.map((address) => address.split(/[?#]/u)[0])].join(" ");
  frame.srcdoc = `<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src ${window.location.origin}; `
    + `style-src 'unsafe-inline'; font-src ${window.location.origin} data:; img-src ${readable}"><style>*{box-sizing:border-box}html,body{height:100%;margin:0;padding:0}`
    + "a{color:inherit;text-decoration:none}button{font-family:inherit;border:none;background:none;color:inherit}</style><body>";
  try {
    await withLoadDeadline(() => new Promise<void>((done, failed) => {
      frame.addEventListener("load", () => {
        const page = frame.contentDocument;
        if (!page) return failed(new Error("The diagram's frame didn't open."));
        page.head.append(Object.assign(page.createElement("style"), { textContent: diagramRules() }));
        const script = page.createElement("script");
        script.type = "module";
        script.src = new URL(drawAddress, window.location.href).href;
        script.addEventListener("load", () => done());
        script.addEventListener("error", () => failed(new Error("The diagram's drawing couldn't be loaded.")));
        page.head.append(script);
      }, { once: true });
      document.body.append(frame);
    }));
  } catch (error) {
    frame.remove();
    throw error;
  }
  return frame;
}

function plainFrame() {
  // One that couldn't be loaded, or was taken out of the page, is opened again.
  const opened = (plain ?? openFrame([])).then((frame) => (frame.isConnected ? frame : openFrame([])));
  plain = opened;
  opened.catch(() => {
    if (plain === opened) plain = null;
  });
  return opened;
}

// How many files each frame had read as they were last measured.
const measured = new WeakMap<Window, number>();

/**
 * Whether a frame that couldn't draw had read one of its files cut short, as
 * a browser can keep one (shared-web/src/appFiles.ts), and it has come whole
 * since. The files are measured only once: most code that can't be drawn is
 * a diagram being written.
 */
async function readCutShort(frame: HTMLIFrameElement): Promise<boolean> {
  const window = frame.contentWindow;
  if (!window) return false;
  const files = window.performance.getEntriesByType("resource").length;
  if (measured.get(window) === files) return false;
  measured.set(window, files);
  return mendAppFilesRead(window).catch(() => false);
}

/** A diagram's SVG as its page draws it, or an error with Mermaid's own words where it can't draw the code. */
export async function drawnDiagram(theme: DiagramTheme, id: string, code: string): Promise<string> {
  const pictures = [...new Set((code.match(SERVER_FILE) ?? []).map(serverFile).filter(Boolean))];
  const frame = await (pictures.length > 0 ? openFrame(pictures) : plainFrame());
  try {
    return await drawnIn(frame, theme, id, code, pictures);
  } catch (error) {
    if (!(await readCutShort(frame))) throw error;
    // What broke as it was read stays broken in its document: the next frame reads it whole.
    frame.remove();
    return await drawnDiagram(theme, id, code);
  } finally {
    if (pictures.length > 0) frame.remove();
  }
}

async function drawnIn(frame: HTMLIFrameElement, theme: DiagramTheme, id: string, code: string, pictures: string[]): Promise<string> {
  const page = frame.contentDocument;
  const draw: DrawDiagram | undefined = (frame.contentWindow as DiagramWindow | null)?.drawDiagram;
  if (!page || !draw) throw new Error("The diagram's drawing couldn't be loaded.");
  // By its language a browser chooses the font of a formula, and of Chinese characters, where none it is told of is there:
  // measured in one and drawn in another, a formula was cut at its foot.
  page.documentElement.lang = document.documentElement.lang;
  page.documentElement.style.fontSize = getComputedStyle(document.documentElement).fontSize;
  const around = getComputedStyle(document.body);
  for (const property of INHERITED) page.body.style.setProperty(property, around.getPropertyValue(property));
  const drawn = await draw(theme, id, code);
  if ("error" in drawn) throw new Error(drawn.error);
  return cleanDrawing(drawn.svg, (address) => pictures.includes(serverFile(address)));
}
