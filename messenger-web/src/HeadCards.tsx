// The cards at a channel's beginning, as Slack's: each a tile of its own
// color with its words at the top and its mark under them — Leafen's own
// mark where Slack's has its pictures. MadeChannelHead.tsx and
// ChannelWelcome.tsx say which stand there.
import type { ReactNode } from "react";

import "./headCards.css";

export type CardTone = "purple" | "teal" | "orange" | "green" | "yellow" | "blue";

export function HeadCards({ children, tall }: { children: ReactNode; tall?: boolean }) {
  return <div className={`m-head-cards${tall ? " m-head-cards-tall" : ""}`}>{children}</div>;
}

export function HeadCard(props: { tone: CardTone; title: string; about?: string; mark: ReactNode; onClick: () => void }) {
  return (
    <button type="button" className="m-head-card" data-tone={props.tone} aria-label={props.title} onClick={props.onClick}>
      <strong>{props.title}</strong>
      {props.about && <span>{props.about}</span>}
      <span className="m-head-card-mark" aria-hidden="true">{props.mark}</span>
    </button>
  );
}
