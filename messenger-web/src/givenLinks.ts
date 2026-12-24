// Canvases, lists and workflows by their links: which a text names, and what
// a card shows of one — its name and how it begins, a workflow's what it says
// of itself —, read once for every place that shows it and again as it changes.
import { useEffect, useState } from "react";

import { ownAddress } from "./address";
import { callMethod, list } from "./api";
import { useLive } from "./liveBus";
import type { Column, Item, View } from "./list/model";

export type GivenLink = { kind: "canvas" | "list" | "workflow" | "section"; id: string; part?: string; origin?: string };

// The most cards under one message.
const MOST = 3;

/** The canvases, lists, workflows and shared sections links name, each once, the first few. */
export function givenIn(links: string[]): GivenLink[] {
  const found: GivenLink[] = [];
  for (const link of links) {
    const at = ownAddress(link);
    const id = at.kind === "shortcut" ? at.link : at.kind === "canvas" || at.kind === "list" || at.kind === "section" ? at.id : "";
    if (!id || found.some((one) => one.id === id) || found.length === MOST) continue;
    const origin = "origin" in at && at.origin ? { origin: at.origin } : {};
    found.push(at.kind === "shortcut" ? { kind: "workflow", id, ...origin } : at.kind === "section" ? { kind: "section", id }
      : { kind: at.kind as "canvas" | "list", id, part: at.kind === "canvas" ? at.section : at.kind === "list" ? at.item : undefined, ...origin });
  }
  return found;
}

export type GivenCard =
  | { title: string; words: string }
  | { title: string; columns: Column[]; views: View[]; tasks: boolean; items: Item[] }
  | { title: string; workflow: string; description: string; image?: string; trigger?: string; link?: string; origin?: string };

// How much of a canvas a card draws.
const WORDS = 1500;

async function readCard(one: GivenLink): Promise<GivenCard | null> {
  // A shared section's is each reader's own, kept as it is now (sharedSections.ts).
  if (one.kind === "section") return null;
  if (one.kind === "workflow") {
    // One of another server's is asked there, and started there.
    const answer = await callMethod("workflows.info", { link: one.id, ...(one.origin ? { origin: one.origin } : {}) });
    const workflow = answer.ok ? (answer.workflow as { id: string; title: string; description?: string; image?: string; trigger?: string }) : null;
    return workflow && { title: workflow.title, workflow: workflow.id, description: workflow.description ?? "", image: workflow.image, trigger: workflow.trigger,
      ...(one.origin ? { link: one.id, origin: one.origin } : {}) };
  }
  // One of another server's is met there by its link's address, and read by way of here from then on.
  const from: Record<string, string> = one.origin ? { origin: one.origin } : {};
  if (one.kind === "canvas") {
    const answer = await callMethod("canvases.getContent", { canvas_id: one.id, ...from });
    if (!answer.ok) return null;
    return { title: String(answer.title ?? ""), words: String((answer.document_content as { markdown?: string } | undefined)?.markdown ?? "").slice(0, WORDS) };
  }
  const begins = () => callMethod("slackLists.items.list", { list_id: one.id, bare: "true", limit: "3" });
  const asked = callMethod("slackLists.info", { list_id: one.id, ...from });
  if (one.origin && !(await asked).ok) return null;
  const [about, items] = await Promise.all([asked, begins()]);
  if (!about.ok) return null;
  const info = about.list;
  const { schema, views, todo_mode } = info.list_metadata;
  const first = (list<Item>(items, "items") ?? []).map((item) => ({ ...item, cells: item.cells ?? {} }));
  return { title: info.title ?? "", columns: schema, views, tasks: todo_mode, items: first };
}

const read = new Map<string, GivenCard | null>();
const asking = new Map<string, Promise<GivenCard | null>>();

export function cardOf(one: GivenLink): Promise<GivenCard | null> {
  let asked = asking.get(one.id);
  if (!asked) {
    asked = readCard(one).then((card) => (read.set(one.id, card), asking.delete(one.id), card));
    asking.set(one.id, asked);
  }
  return asked;
}

/** Whether one was read here for the reader: another server's link then opens here, not there. */
export const isReadHere = (id: string) => Boolean(read.get(id));

/** A canvas's or a list's card: null where there is none to show the
 * reader, undefined until it is read. */
export function useGivenCard(one: GivenLink): GivenCard | null | undefined {
  const [card, setCard] = useState(() => read.get(one.id));
  useEffect(() => {
    let here = true;
    void cardOf(one).then((now) => here && setCard(now));
    return () => void (here = false);
  }, [one.id]);
  useLive((event) => {
    if ((event.type === "file_change" || event.type === "file_deleted") && event.file_id === one.id) void cardOf(one).then(setCard);
  });
  return card;
}
