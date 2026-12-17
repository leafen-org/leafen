// A message's links to the server's other services' things, under it as
// Slack's Google Drive cards: to each reader as the holding service lets
// them — its title, what it is and its picture where they can open it; that
// they can't, and that opening it is the way to ask for access, where they
// can't; that it was deleted where it was. Slack's card is the one who
// shared it's for everyone, as of when it was made; here it is each
// reader's own and read as it is now — what each may open differs, and a
// copy would split who may see it from the file's own sharing —, so it has
// no "as of" line. Nothing of it is kept in the message.
import { useState, type SyntheticEvent } from "react";

import { serverPath } from "@leafen/shared-web/serverOrigin";

import * as I from "./icons";
import { linksIn, type ServiceCard, useServiceCards } from "./serviceLinks";
import type { Word, Words } from "./words";

// A service's name in the reader's words.
const serviceNames: Record<string, Word> = { pages: "servicePages", drive: "serviceDrive" };

/** A service's name for a card, in the reader's words. */
export function serviceName(t: Words, service: string): string {
  const word = serviceNames[service];
  return word ? t(word) : service;
}

/** An address on the server, as the screens reach it. */
function onServer(value?: string): string | undefined {
  if (!value) return undefined;
  return value.startsWith("/") ? serverPath(value) : value;
}

const hideBroken = (event: SyntheticEvent<HTMLImageElement>) => {
  event.currentTarget.style.display = "none";
};

// What a card says the thing is, as Slack's Drive card says "Document in
// Google Docs" under its title.
const kindWords: Record<string, Word> = {
  page: "serviceKindPage",
  database: "serviceKindDatabase",
  file: "serviceKindFile",
  folder: "serviceKindFolder",
  shared_drive: "serviceKindFolder",
};

function Card({ t, card }: { t: Words; card: ServiceCard }) {
  if (!card.can_open) {
    return (
      <div className="m-link-card m-service-card">
        <div className="m-link-card-words">
          <a className="m-service-card-shut" href={card.url} target="_blank" rel="noreferrer noopener">
            <I.Lock size={14} />
            {t(card.gone ? "serviceGone" : "serviceCantOpen")}
          </a>
        </div>
      </div>
    );
  }
  const icon = card.icon && !card.icon.startsWith("/") && !/^https?:/.test(card.icon) ? card.icon : "";
  const kind = kindWords[card.kind ?? ""];
  return (
    <div className="m-link-card m-service-card">
      <div className="m-link-card-words">
        <div className="m-service-card-head">
          <span className="m-service-card-icon" aria-hidden="true">{icon || (card.kind === "folder" || card.kind === "shared_drive" ? <I.Files size={20} /> : <I.Canvas size={20} />)}</span>
          <span>
            <a className="m-link-card-title" href={card.url} target="_blank" rel="noreferrer noopener">{card.title || t("untitled")}</a>
            <span className="m-link-card-site">{kind ? t(kind) : serviceName(t, card.service)}</span>
          </span>
        </div>
        {card.gone && <p className="m-link-card-text">{t("serviceInTrash")}</p>}
        {card.thumbnail && <img className="m-service-card-picture" src={onServer(card.thumbnail)} alt="" loading="lazy" onError={hideBroken} />}
      </div>
    </div>
  );
}

// A card with its service's name above it, which folds it away as Slack's
// "Google Docs ▾" does.
function Folding({ t, card }: { t: Words; card: ServiceCard }) {
  const [open, setOpen] = useState(true);
  return (
    <div className="m-service-cards">
      <div className="m-files-head">
        <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>
          {serviceName(t, card.service)} <I.Caret size={10} />
        </button>
      </div>
      {open && <Card t={t} card={card} />}
    </div>
  );
}

export function ServiceLinkCards({ t, text, blocks }: { t: Words; text: string; blocks?: unknown }) {
  const links = linksIn(text, blocks);
  const cards = useServiceCards(links);
  const shown = links.filter((link) => cards[link]);
  if (shown.length === 0) return null;
  return (
    <>
      {shown.map((link) => (
        <Folding key={link} t={t} card={cards[link]!} />
      ))}
    </>
  );
}
