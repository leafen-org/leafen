import { blockItemText } from "./blockItemLabels";
import type { HtmlFrameState } from "./useHtmlFrame";
import styles from "./HtmlEmbedBlock.module.css";

/** An uploaded HTML file drawn in its ticketed frame (useHtmlFrame), or why it isn't. */
export function HtmlFrameView({ state, title, className, lazy = false }: { state: HtmlFrameState; title: string; className?: string; lazy?: boolean }) {
  if (state.kind === "ready") {
    return <iframe src={state.url} title={title} className={className ? `${styles.page} ${className}` : styles.page} sandbox="allow-scripts" referrerPolicy="no-referrer"
      loading={lazy ? "lazy" : undefined} data-html-embed-frame />;
  }
  return (
    <div className={styles.frameState} role="status">
      {state.kind === "loading" ? blockItemText("htmlEmbed.loading")
        : state.kind === "off" ? blockItemText("htmlEmbed.off")
          : state.kind === "signedOut" ? blockItemText("embed.publicUnavailable") : blockItemText("htmlEmbed.failed")}
    </div>
  );
}
