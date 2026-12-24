// What the engines' accessibility checks find of a file, said in the screen's words: each engine names its rules in
// English, a document's by a rule's name, a presentation's and a spreadsheet's by the words alone. Each finding has the
// place it is at, which its line goes to, and the change that mends it where one does.
import { formatNumber, t, type MessageKey } from "../i18n";
import type { Call } from "../engineCalls";
import type { Kind } from "../engine";

type Engine = (command: string, params?: object) => Promise<unknown>;
export type Finding = { said: string; where?: string; go: Call[]; mend?: { label: MessageKey; calls: Call[] } };

type InDocument = { rule?: string; issue: string; what?: string; pos?: object; select?: object; action?: { command: string; params?: object } };
const things: Record<string, MessageKey> = {
  picture: "check.picture", chart: "check.chart", textBox: "check.textBox", shape: "check.shape", group: "check.group", object: "check.object",
};
const mends: Record<string, MessageKey> = { "object.altText": "check.decorative", "arrange.wrap": "check.inline", "table.repeatHeader": "check.repeatHeader" };

/** A document's finding by its rule; the engine's own words for a rule not known here. */
function saidOfDocument({ rule, issue }: InDocument): string {
  const [first = 0, second = 0] = (issue.match(/\d+(?:\.\d+)?/gu) ?? []).map(Number);
  switch (rule) {
    case "docTitle": return t("check.docTitle");
    case "headingOrder": return t("check.headingOrder", { level: first, before: second });
    case "blankParagraphs": return t("check.blankParagraphs", { n: formatNumber(first), count: first });
    case "altText": return t(issue.includes("file name") ? "check.altIsFile" : "check.needsAlt");
    case "floating": return t("check.floating");
    case "contrast": return t("check.contrast", { ratio: formatNumber(first, { minimumFractionDigits: 1, maximumFractionDigits: 1 }) });
    case "tableAltText": return t("check.tableNoAlt");
    case "tableHeader": return t("check.tableNoHeader");
    case "blankRow": return t("check.blankRow", { n: first });
    case "blankColumn": return t("check.blankColumn", { n: first });
    case "mergedCells": return t("check.tableMerged");
    case "linkText": return t("check.linkText");
    default: return issue;
  }
}

async function ofDocument(engine: Engine): Promise<Finding[]> {
  const answer = (await engine("file.accessibility", {})) as { issues?: InDocument[] } | InDocument[];
  return (Array.isArray(answer) ? answer : answer.issues ?? []).map((found) => {
    const go: Call[] = found.select ? [["select.range", found.select]] : found.pos ? [["caret.set", { pos: found.pos }]] : [];
    const label = found.action && mends[found.action.command];
    return {
      said: saidOfDocument(found), where: found.what && things[found.what] ? t(things[found.what]) : undefined, go,
      ...(label ? { mend: { label, calls: [...go, [found.action!.command, found.action!.params ?? {}]] as Call[] } } : {}),
    };
  });
}

type InDeck = { slide: number; shape?: number; name?: string; issue: string };
async function ofDeck(engine: Engine): Promise<Finding[]> {
  return ((await engine("review.accessibility", {})) as InDeck[]).map(({ slide, shape, name, issue }) => {
    const ratio = /\((\d+(?:\.\d+)?):1\)/u.exec(issue)?.[1];
    return {
      said: ratio ? t("check.contrast", { ratio: formatNumber(Number(ratio), { minimumFractionDigits: 1, maximumFractionDigits: 1 }) })
        : issue === "Missing slide title" ? t("check.noSlideTitle") : issue === "Missing alternative text" ? t("check.needsAlt") : issue,
      where: [t("check.slide", { n: slide + 1 }), name].filter(Boolean).join(" · "),
      go: [["slide.go", { index: slide }], ...(shape === undefined ? [] : [["edit.select", { ids: [shape] }] as Call])],
    };
  });
}

type InBook = { sheet: string; issue: string; count?: number; object?: string };
const ofBookSaid: Record<string, MessageKey> = { "Missing alternative text": "check.noAlt", "Merged cells": "check.merged", "Default sheet name": "check.sheetNames" };
async function ofBook(engine: Engine): Promise<Finding[]> {
  const found = new Map<string, InBook & { count: number }>();
  for (const one of (await engine("review.checkAccessibility", {})) as InBook[]) {
    const key = JSON.stringify([one.issue, one.sheet]);
    found.set(key, { ...one, count: (found.get(key)?.count ?? 0) + (one.count ?? 1) });
  }
  return [...found.values()].map(({ sheet, issue, count }) => ({
    said: ofBookSaid[issue] ? t(ofBookSaid[issue]) : issue,
    where: issue === "Default sheet name" ? sheet : `${sheet} (${formatNumber(count)})`,
    go: [["sheet.activate", { sheet }]],
  }));
}

export const findingsOf = (kind: Kind, engine: Engine): Promise<Finding[]> => (kind === "docx" ? ofDocument(engine) : kind === "pptx" ? ofDeck(engine) : ofBook(engine));
