import mermaid from "mermaid";

// Draws a diagram in the document this runs in, which lets it read nothing from outside
// (diagramFrame.ts loads it there). Mermaid reads a picture as it draws, before there is an
// SVG to clean: a node's picture for its size, and the words' markup and the style as they
// stand in the document to be measured.

export type DiagramTheme = "dark" | "neutral";
export type DrawDiagram = (theme: DiagramTheme, id: string, code: string) => Promise<{ svg: string } | { error: string }>;
export type DiagramWindow = Window & { drawDiagram?: DrawDiagram };

// Diagrams use Mermaid's grey "neutral" theme in the system's sans-serif type
// (MERMAID_FONT), a node's words wrapped at 120px, in the classic look: Mermaid 12
// draws some kinds in its "neo" look unless one is named. The layout is each kind's
// own, ELK for a flowchart, whose lines run straight, and one that spreads around the
// root for a mind map, and is not named: one named would be every kind's. A diagram's
// own settings still win.
const MERMAID_FONT = "ui-sans-serif, -apple-system, BlinkMacSystemFont, \"Segoe UI\", Helvetica, Arial, sans-serif";
// The code is drawn after a line of settings, so what it can't draw counts
// the code's lines from 2 and quotes it from a new line ("Parse error on
// line 4" for a 3-line code, "for text: ⏎x"). One that begins with its settings or its
// title between two "---" is drawn as it is: they are read on the first line alone.
const MERMAID_LEAD = "%%{init: {}}%%\n";
const HEADED = /^---\s*\n/u;
// A picture from outside, which isn't read, leaves its place in the diagram.
const NO_PICTURE = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7";

let drawnTheme: DiagramTheme | null = null;

const DocumentImage = window.Image;
/** A picture Mermaid reads for its size: one the document may not read is an empty one, where it would end the drawing. */
class SizedImage extends DocumentImage {
  async decode() {
    try {
      await super.decode();
    } catch (error) {
      if (new URL(this.src, document.baseURI).origin === window.origin) throw error;
      super.src = NO_PICTURE;
      await super.decode();
    }
  }
}
window.Image = SizedImage as typeof Image;

(window as DiagramWindow).drawDiagram = async (theme, id, code) => {
  if (drawnTheme !== theme) {
    mermaid.initialize({ startOnLoad: false, theme, look: "classic", securityLevel: "strict", fontFamily: MERMAID_FONT,
      flowchart: { wrappingWidth: 120 } });
    drawnTheme = theme;
  }
  try {
    return { svg: (await mermaid.render(id, `${HEADED.test(code) ? "" : MERMAID_LEAD}${code}`)).svg };
  } catch (error) {
    return { error: error instanceof Error ? error.message : String(error) };
  } finally {
    document.getElementById(id)?.remove();
    document.getElementById(`d${id}`)?.remove();
  }
};
