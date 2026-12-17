// The first page of a service's settings: its name and how it stands on the
// left, its sections on the right, each a card that opens one.
import type { ReactNode } from "react";
import { Icon } from "../icons";
import { ConsoleLink, Crumbs, type Step } from "./parts";
import { SideCard, type Subject } from "./SideCard";

export type SectionCard = { path: string; title: string; body: string; state?: ReactNode };

export function SectionCards({ subject, steps, side, cards }: { subject: Subject; steps: Step[]; side?: ReactNode; cards: SectionCard[] }) {
  return (
    <>
      <Crumbs steps={steps} />
      <div className="ac-columns">
        <SideCard subject={subject}>{side}</SideCard>
        <div className="ac-stack">
          {cards.map((card) => (
            <ConsoleLink key={card.path} path={card.path} className="ac-box ac-section-card">
              <span className="ac-section-title">{card.title}</span>
              {card.state && <span className="ac-section-state">{card.state}</span>}
              <Icon name="down" size={20} />
              <span className="ac-section-body">{card.body}</span>
            </ConsoleLink>
          ))}
        </div>
      </div>
    </>
  );
}
