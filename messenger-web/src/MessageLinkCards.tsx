// The messages a message links to, a card under it each: the message as its
// reader reads it now, as a forwarded one is drawn. One they can't read has
// none. Whoever wrote the link takes its card away by the ✕ at its corner.
import { useState } from "react";

import { Confirm } from "./Confirm";
import { SharedCard } from "./Forward";
import * as I from "./icons";
import { useLinkedMessages, type MessageAt } from "./messageLinks";
import type { Words } from "./words";
import "./messageLinks.css";

export function MessageLinkCard(props: { t: Words; language: string; at: MessageAt; names: Record<string, string>; me: string; onRemove?: (url: string) => void }) {
  const { t, at, onRemove } = props;
  const [asking, setAsking] = useState(false);
  const one = useLinkedMessages([at], props.names)[at.key];
  if (!one) return null;
  return (
    <div className="m-message-link-card">
      <SharedCard t={t} language={props.language} shared={one} names={props.names} me={props.me} />
      {onRemove && (
        <button type="button" className="m-link-card-remove" aria-label={t("removePreview")} title={t("removePreview")} onClick={() => setAsking(true)}>
          <I.Close size={14} />
        </button>
      )}
      {asking && (
        <Confirm t={t} title={t("removePreviewTitle")} yes={t("removePreviewYes")} danger onClose={() => setAsking(false)} onYes={() => (setAsking(false), onRemove?.(at.url))} />
      )}
    </div>
  );
}
