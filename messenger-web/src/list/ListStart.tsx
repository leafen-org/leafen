// What a list nothing is written in yet offers to start from: a band at its
// foot with templates and the way to the rest of them, or, the band put away,
// a line under its items that brings it back. The template chosen fills this
// very list (slackLists.fill). And the round "+" over its end, once the band
// isn't there: an item more, opened to be written.
import { useState } from "react";

import "./listStart.css";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { acted } from "../act";
import * as I from "../icons";
import { ListTemplates } from "../TemplateGallery";
import type { Words } from "../words";
import { useList } from "./Cell";
import { isTask, type Item } from "./model";
import { TEMPLATES } from "./templates";
import type { ListData } from "./useListData";

// The band's templates, in its order; every other is in the gallery.
const OFFERED = ["project", "bugs", "deals", "quarter"];

/** Whether a list is as it was made, empty and of no template: its name and
 * fields those every list begins with, nothing in it changed since. */
export function unwritten(t: Words, info: ListData["info"], items: Item[]): boolean {
  const { schema, description, is_template } = info.list_metadata;
  return !is_template && !description && (!info.title || info.title === t("untitledList")) && info.updated <= info.created
    && schema.every((column) => (column.is_primary_column ? column.name === "Name" : isTask(column))) && items.every((item) => Object.keys(item.cells).length === 0);
}

export function ListStart(props: { shut: boolean; onShut: (shut: boolean) => void; onFilled: () => void }) {
  const list = useList();
  const { t } = list;
  // The gallery open: at one template alone, or ("") at all of them.
  const [gallery, setGallery] = useState<string | null>(null);
  const fill = async (args: Record<string, string>) => {
    setGallery(null);
    if ((await acted("slackLists.fill", { list_id: list.id, ...args })).ok) props.onFilled();
  };
  if (props.shut)
    return (
      <p className="m-list-start-line">
        {sentencePlaces({ templates: <button type="button" className="m-link-button" onClick={() => props.onShut(false)}>{t("listStartAgainLink")}</button> }, (at) => t("listStartAgain", at))}
      </p>
    );
  return (
    <section className="m-list-start" aria-label={t("browseTemplates")}>
      <strong>{t("browseTemplates")}</strong>
      <div className="m-list-start-picks">
        {OFFERED.map((key) => <button key={key} type="button" className="m-outline" onClick={() => setGallery(key)}>{t(TEMPLATES.find((one) => one.key === key)!.title)}</button>)}
        <button type="button" className="m-link-button" onClick={() => setGallery("")}>{t("listStartMore")}</button>
      </div>
      <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => props.onShut(true)}><I.Close size={20} /></button>
      {gallery !== null && <ListTemplates t={t} names={list.named.users} first={gallery || undefined} alone={gallery !== ""} onClose={() => setGallery(null)} onPick={(args) => void fill(args)} />}
    </section>
  );
}

/** The round "+": an item at the end, its window open on its name. */
export function AddRound({ onAdd }: { onAdd: () => void }) {
  const { t } = useList();
  return <button type="button" className="m-list-round" aria-label={t("addItemToList")} title={t("addItem")} onClick={onAdd}><I.Plus size={20} /></button>;
}
