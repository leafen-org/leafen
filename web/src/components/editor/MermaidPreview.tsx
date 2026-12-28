import { useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import styles from "./editorStyles.generated.module.css";
import { withLoadDeadline } from "@/lib/lazyScreen";
import { HtmlDiv } from "@/lib/innerHtml";

let mermaidModule: typeof import("mermaid").default | null = null;
let mermaidInitTheme: "dark" | "neutral" | null = null;
// Diagrams use Mermaid's grey "neutral" theme in the system's sans-serif type
// (MERMAID_FONT), a node's words in a 120px box and 40px between ranks
// (EditorNotationBlocks.module.css), in the classic look: Mermaid 12 draws some
// kinds in its "neo" look unless one is named. The layout is each kind's own, ELK
// for a flowchart, whose lines run straight, and is not named: naming ELK gives it
// to a mind map too, which can't be drawn by it. A diagram's own settings still win.
const MERMAID_FONT = "ui-sans-serif, -apple-system, BlinkMacSystemFont, \"Segoe UI\", Helvetica, Arial, sans-serif";
const MERMAID_SOURCE_MAX_TEXT_CHARS = 20_000_000;
// The code is drawn after a line of settings, so what it can't draw counts
// the code's lines from 2 and quotes it from a new line ("Parse error on
// line 4" for a 3-line code, "for text: ⏎x").
const MERMAID_LEAD = "%%{init: {}}%%\n";
// A mind map stands as a tree under its root, laid out by dagre.
const MIND_MAP_LEAD = "%%{init: {\"layout\": \"dagre\"}}%%\n";

function assertMermaidSourceBound(source: string) {
  if (source.length > MERMAID_SOURCE_MAX_TEXT_CHARS) {
    throw new Error("Mermaid source limit exceeded");
  }
}

async function ensureMermaid(theme: "dark" | "neutral") {
  if (!mermaidModule) {
    mermaidModule = (await withLoadDeadline(() => import("mermaid"))).default;
  }
  if (mermaidInitTheme !== theme) {
    mermaidModule.initialize({ startOnLoad: false, theme, look: "classic", securityLevel: "strict", fontFamily: MERMAID_FONT,
      flowchart: { wrappingWidth: 120, rankSpacing: 40 } });
    mermaidInitTheme = theme;
  }
  return mermaidModule;
}

/** A diagram's SVG, with no link in it, drawn from its code after its line of settings. */
async function drawnSvg(theme: "dark" | "neutral", id: string, code: string) {
  const mermaid = await ensureMermaid(theme);
  let kind = "";
  try {
    kind = mermaid.detectType(code);
  } catch {
    // No kind of diagram: drawing it says so, in the words the page shows.
  }
  return withoutLinks((await mermaid.render(id, `${kind === "mindmap" ? MIND_MAP_LEAD : MERMAID_LEAD}${code}`)).svg);
}

/**
 * A diagram's SVG with no link left in it: a node's `click` link, https or
 * javascript:, keeps its node but goes nowhere (Mermaid kept an https one,
 * and a press on the node took the whole tab to it). Parsed as the page
 * parses markup, in a template, whose content runs and fetches nothing.
 */
function withoutLinks(svg: string) {
  if (!/<a[\s>]/u.test(svg)) return svg;
  const holder = document.createElement("template");
  holder.innerHTML = svg;
  for (const link of holder.content.querySelectorAll("a")) {
    link.removeAttribute("href");
    link.removeAttributeNS("http://www.w3.org/1999/xlink", "href");
  }
  return holder.innerHTML;
}

function currentMermaidTheme(): "dark" | "neutral" {
  if (typeof document === "undefined") return "neutral";
  return document.documentElement.dataset.theme === "dark" ? "dark" : "neutral";
}

/**
 * A diagram's SVG as its page draws it in the light theme, for paper
 * (printExportMermaid.ts); it throws where Mermaid can't draw the code.
 */
export async function mermaidSvgForPaper(source: string, id: string): Promise<string> {
  assertMermaidSourceBound(source);
  try {
    return await drawnSvg("neutral", id, source.trim());
  } finally {
    document.getElementById(id)?.remove();
    document.querySelector(`#d${id}`)?.remove();
  }
}

export function MermaidPreview({ source, blockId, onBroken }: { source: string; blockId: string; onBroken?(broken: boolean): void }) {
  assertMermaidSourceBound(source);
  const [svg, setSvg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => onBroken?.(error !== null), [error, onBroken]);
  const [theme, setTheme] = useState<"dark" | "neutral">(() => currentMermaidTheme());
  const renderId = useId().replace(/[^a-zA-Z0-9_-]/g, "");
  const diagramLabelId = `${renderId}-label`;
  const diagramSourceId = `${renderId}-source`;
  const { t } = useTranslation(["mermaidPreview", "common"]);
  const trimmedSource = source.trim();

  useEffect(() => {
    const root = document.documentElement;
    const observer = new MutationObserver(() => setTheme(currentMermaidTheme()));
    observer.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    let cancelled = false;
    const trimmed = source.trim();
    const timer = window.setTimeout(() => {
      if (!trimmed) {
        if (cancelled) return;
        setSvg(null);
        setError(null);
        return;
      }
      const uid = `mermaid-${blockId}-${renderId}-${Date.now()}`;
      drawnSvg(theme, uid, trimmed)
        .then((drawn) => {
          if (cancelled) return;
          setSvg(drawn);
          setError(null);
        })
        .catch((err: unknown) => {
          if (cancelled) return;
          document.getElementById(uid)?.remove();
          document.querySelector(`#d${uid}`)?.remove();
          setSvg(null);
          setError(err instanceof Error ? err.message : String(err));
        });
    }, 300);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [source, theme, blockId, renderId]);

  return (
    <div
      className={styles.mermaidPreview}
      contentEditable={false}
      aria-busy={!error && !svg && trimmedSource.length > 0}
    >
      {error ? (
        <div
          className={styles.mermaidError}
          role="alert"
          aria-live="assertive"
          aria-atomic="true"
        >
          {/* All of it in red under a rule below the code. */}
          <pre className={styles.mermaidErrorRaw}><span className={styles.mermaidErrorTitle}>{t("mermaidPreview:syntaxError")}</span>{error}</pre>
        </div>
      ) : svg ? (
        <div
          className={styles.mermaidDiagram}
          role="img"
          aria-labelledby={diagramLabelId}
          aria-describedby={diagramSourceId}
        >
          <span id={diagramLabelId} className={styles.srOnly}>
            {t("mermaidPreview:diagramLabel")}
          </span>
          <span id={diagramSourceId} className={styles.srOnly}>
            {t("mermaidPreview:sourceDescription", { source: trimmedSource })}
          </span>
          <HtmlDiv aria-hidden="true" html={svg} />
        </div>
      ) : (
        <div className={styles.mermaidEmpty} role="status" aria-live="polite">
          {t("mermaidPreview:emptyPreview")}
        </div>
      )}
    </div>
  );
}
