import { useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import styles from "./editorStyles.generated.module.css";
import { HtmlDiv } from "@/lib/innerHtml";
import { drawnDiagram } from "./diagramFrame";

const MERMAID_SOURCE_MAX_TEXT_CHARS = 20_000_000;

function assertMermaidSourceBound(source: string) {
  if (source.length > MERMAID_SOURCE_MAX_TEXT_CHARS) {
    throw new Error("Mermaid source limit exceeded");
  }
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
  return await drawnDiagram("neutral", id, source.trim());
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
      drawnDiagram(theme, uid, trimmed)
        .then((drawn) => {
          if (cancelled) return;
          setSvg(drawn);
          setError(null);
        })
        .catch((err: unknown) => {
          if (cancelled) return;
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
