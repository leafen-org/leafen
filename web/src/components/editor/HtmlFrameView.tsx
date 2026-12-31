import { useEffect, useLayoutEffect, useRef } from "react";
import { blockItemText } from "./blockItemLabels";
import type { HtmlFrameReady, HtmlFrameState } from "./useHtmlFrame";
import styles from "./HtmlEmbedBlock.module.css";

/** An uploaded HTML file drawn in its ticketed frame (useHtmlFrame), or why it isn't. */
export function HtmlFrameView({ state, title, className, lazy = false }: { state: Exclude<HtmlFrameState, { kind: "shut" }>; title: string; className?: string; lazy?: boolean }) {
  if (state.kind === "ready") return <HtmlFrame state={state} title={title} className={className} lazy={lazy} />;
  return (
    <div className={styles.frameState} role="status">
      {state.kind === "loading" ? blockItemText("htmlEmbed.loading") : state.kind === "away" ? blockItemText("showsWhenConnected")
        : state.kind === "off" ? blockItemText("htmlEmbed.off")
          : state.kind === "signedOut" ? blockItemText("embed.publicUnavailable") : blockItemText("htmlEmbed.failed")}
    </div>
  );
}

/** How long after its frame loaded a page that came may take to be heard: a frame with no origin is a process of its own. */
const WORD_MS = 300;

function HtmlFrame({ state: { url, kept, onStopped, again, came, missed }, title, className, lazy }: { state: HtmlFrameReady; title: string; className?: string; lazy: boolean }) {
  const frame = useRef<HTMLIFrameElement>(null);
  // Loaded with no word of that script, the browser shows a page of its own in place of the one that didn't come.
  const here = useRef(false), unsaid = useRef(0);
  useEffect(() => () => window.clearTimeout(unsaid.current), []);
  const onLoad = () => { if (!here.current) unsaid.current = window.setTimeout(() => { if (!here.current) said.current.missed(); }, WORD_MS); };
  // The frame's script (internal/app/app_platform_html_page.js) speaks before the file's first word: heard from the moment the frame is in the page.
  const said = useRef({ onStopped, again, came, missed });
  said.current = { onStopped, again, came, missed };
  useLayoutEffect(() => {
    let leave = () => {};
    const hear = (event: MessageEvent<{ leafen?: unknown } | null>) => {
      if (!event.source || event.source !== frame.current?.contentWindow) return;
      if (event.data?.leafen === "html-frame" && event.ports[0]) {
        here.current = true;
        said.current.came();
        leave();
        leave = kept.join(event.ports[0], (words) => said.current.onStopped(words));
      } else if (event.data?.leafen === "html-again") said.current.again();
    };
    window.addEventListener("message", hear);
    return () => {
      window.removeEventListener("message", hear);
      leave();
    };
  }, [kept]);
  return <iframe ref={frame} name={kept.name} src={url} title={title} className={className ? `${styles.page} ${className}` : styles.page} sandbox="allow-scripts"
    referrerPolicy="no-referrer" loading={lazy ? "lazy" : undefined} onLoad={onLoad} data-html-embed-frame />;
}

/** One line under the frame once a script of the file's stopped on an error, in the browser's own words: the file's page itself says nothing. */
export function HtmlFrameStopped({ state, className }: { state: HtmlFrameState; className?: string }) {
  if (state.kind !== "ready" || state.stopped === undefined) return null;
  return <p className={className ? `${styles.stopped} ${className}` : styles.stopped} role="status" data-html-embed-stopped>
    {state.stopped ? blockItemText("htmlEmbed.stoppedSaying", { error: state.stopped }) : blockItemText("htmlEmbed.stopped")}
  </p>;
}
