import type { CSSProperties, ReactNode } from "react";
import { GuideWindowBar } from "./GuideParts";
import styles from "./GuideChat.module.css";

// A chat with an AI agent, as every moving guide draws one: a plain window of
// Leafen's own, after no company's app, so a person sees the agent they use
// in it, whichever it is. A scene gives the words and says when each part
// comes; how a chat looks is here.

/**
 * The chat's window: its bar, the messages from the top, and at the foot
 * where the next one is written.
 */
export function GuideChat({ title, children, composer }: {
  title: string;
  children: ReactNode;
  /** The box below the messages: a GuideComposer. */
  composer: ReactNode;
}) {
  return (
    <>
      <GuideWindowBar title={title} />
      <div className={styles.chat}>
        <div className={styles.messages}>{children}</div>
        {composer}
      </div>
    </>
  );
}

/** What the person sent, at the window's end side. */
export function GuideChatAsk({ children }: { children: ReactNode }) {
  return <div className={styles.ask}>{children}</div>;
}

/** What the agent says, or asks in a card, beside its face. */
export function GuideChatAnswer({ children, className = "", style }: {
  children: ReactNode;
  /** When it comes: a scene's own class and times. */
  className?: string;
  style?: CSSProperties;
}) {
  return (
    <div className={`${styles.answer} ${className}`} style={style}>
      <GuideAgentFace />
      <div className={styles.answerBody}>{children}</div>
    </div>
  );
}

/** An agent's face: a small plain one, no product's mark. */
export function GuideAgentFace({ large = false }: { large?: boolean }) {
  return (
    <svg className={`${styles.face} ${large ? styles.faceLarge : ""}`} viewBox="0 0 24 24" aria-hidden="true">
      <path d="M12 3.2v2.6" />
      <circle cx="12" cy="2.6" r="1.3" className={styles.faceInk} />
      <rect x="3" y="5.8" width="18" height="14.4" rx="5.4" />
      <circle cx="8.9" cy="12.4" r="1.5" className={styles.faceInk} />
      <circle cx="15.1" cy="12.4" r="1.5" className={styles.faceInk} />
      <path d="M9.4 16.2c1.5 1 3.7 1 5.2 0" />
    </svg>
  );
}

/** What the empty box says. */
export function GuideWriteHint({ children }: { children: ReactNode }) {
  return <span className={styles.writeHint}>{children}</span>;
}

/**
 * Where a message is written, with its round send button, blue only where the
 * scene sends: what `send` holds — the cursor pressing it — stands in the
 * button. The box is the cursor's target "composer".
 */
export function GuideComposer({ children, send }: { children: ReactNode; send?: ReactNode }) {
  return (
    <div className={styles.composer} data-guide-target="composer">
      <div className={styles.writing}>{children}</div>
      <span className={styles.send} data-sends={send ? "" : undefined}>
        <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 13V3.4M3.8 7.4 8 3.2l4.2 4.2" /></svg>
        {send}
      </span>
    </div>
  );
}
