/**
 * A printable export's Mermaid diagrams, which the server writes as their
 * code, marked with what their page shows (data-mermaid-shown,
 * workspace_export_document_html_media.go): the frame it prints in runs no
 * script, so the app draws each with its own Mermaid in the light theme paper
 * takes, in the code's place where the page shows the diagram, alone or
 * beside its code (a diagram its page shows beside its code prints alone);
 * one whose page shows its code alone stays its code. A diagram Mermaid can't
 * draw keeps its code, as the page shows its error with the code
 * (2026-12-02: every printed diagram was its code).
 */
export async function drawPrintedMermaid(printed: Document) {
  const blocks = Array.from(printed.querySelectorAll<HTMLElement>("pre[data-mermaid-shown]"))
    .filter((block) => block.dataset.mermaidShown !== "code");
  if (blocks.length === 0) return;
  const { mermaidSvgForPaper } = await import("@/components/editor/MermaidPreview");
  for (const [index, block] of blocks.entries()) {
    const source = block.textContent ?? "";
    if (!source.trim()) continue;
    let svg: string;
    try {
      svg = await mermaidSvgForPaper(source, `printed-mermaid-${index}-${Date.now()}`);
    } catch {
      continue;
    }
    const drawn = new DOMParser().parseFromString(svg, "image/svg+xml").documentElement;
    if (drawn.nodeName !== "svg") continue;
    const diagram = printed.createElement("div");
    diagram.className = "mermaid-diagram";
    diagram.style.textAlign = "center";
    diagram.append(printed.importNode(drawn, true));
    block.replaceWith(diagram);
  }
}
