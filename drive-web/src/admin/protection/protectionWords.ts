// How the console says a data protection rule: its data types, what a
// condition looks at and how, its actions and its severity.
import { t, type MessageKey } from "../../i18n";
import { mostOf, type Choice, type Field, type Label } from "../../labels/labelsApi";
import type { ActionType, Detector, Expression, Rule, Severity, Test } from "./protectionApi";
import { labelled, listed } from "../../i18n/joined";

export const typeName = (name: string) => t(`dlp.type.${name}` as MessageKey);

/** What a condition looks at, each with how it can be asked. */
export const sources: { source: string; label: MessageKey; asks: string[] }[] = [
  { source: "all_content", label: "dlp.source.all", asks: ["matches_dlp_detector", "contains", "contains_word", "matches_regex_detector", "matches_word_list"] },
  { source: "body", label: "dlp.source.body", asks: ["matches_dlp_detector", "contains", "contains_word", "matches_regex_detector", "matches_word_list"] },
  { source: "title", label: "dlp.source.title", asks: ["matches_dlp_detector", "contains", "contains_word", "ends_with", "starts_with", "matches_regex_detector", "matches_word_list"] },
  { source: "suggestion", label: "dlp.source.suggestion", asks: ["matches_dlp_detector", "contains", "contains_word", "matches_regex_detector", "matches_word_list"] },
  { source: "file_name", label: "dlp.source.fileName", asks: ["contains", "contains_word"] },
  { source: "file_extension", label: "dlp.source.extension", asks: ["equals"] },
  { source: "file_type", label: "dlp.source.type", asks: ["matches_mime_types"] },
  { source: "label", label: "dlp.source.label", asks: ["is"] },
];

export const asks: Record<string, MessageKey> = {
  matches_dlp_detector: "dlp.ask.type", contains: "dlp.ask.contains", contains_word: "dlp.ask.word", ends_with: "dlp.ask.ends", starts_with: "dlp.ask.starts",
  matches_regex_detector: "dlp.ask.expression", matches_word_list: "dlp.ask.words", equals: "dlp.ask.equals", matches_mime_types: "dlp.ask.mime", is: "dlp.ask.is",
};

/** The kinds of file a condition names at once. */
export const fileKinds: Record<string, MessageKey> = {
  document: "dlp.file.document", spreadsheet: "dlp.file.spreadsheet", presentation: "dlp.file.presentation", pdf: "kind.pdf", image: "kind.image", video: "kind.video", audio: "kind.audio",
  text: "kind.text", archive: "kind.archive",
};

export const likelihoods: Record<string, MessageKey> = { VERY_UNLIKELY: "dlp.sure.veryLow", UNLIKELY: "dlp.sure.low", POSSIBLE: "dlp.sure.medium", LIKELY: "dlp.sure.high", VERY_LIKELY: "dlp.sure.veryHigh" };
export const severities: Record<Severity, MessageKey> = { LOW: "dlp.severity.low", MEDIUM: "dlp.severity.medium", HIGH: "dlp.severity.high" };
export const actions: Record<ActionType, MessageKey> = {
  blockAccess: "dlp.action.block", warnUser: "dlp.action.warn", restrictCopyPrintDownload: "dlp.action.noCopy", applyLabels: "dlp.action.label", auditOnly: "dlp.action.audit",
};

/** A rule's action in a line. */
export const actionName = (rule: Pick<Rule, "action">) => t(rule.action.type === "blockAccess" && rule.action.sharing ? "dlp.action.blockSome" : actions[rule.action.type]);

export const freshTest = (): Test => ({ source: "all_content", function: "matches_dlp_detector", values: [""], likelihood: "LIKELY", minimumMatchCount: 1, minimumUniqueMatchCount: 1 });

const detectorName = (detectors: Detector[], id: string) => detectors.find((each) => each.id === id)?.displayName ?? t("dlp.detectorGone");

/** What the rules' screens know: the data types, the organization's detectors and its published labels. */
export type Known = { types: string[]; detectors: Detector[]; labels: Label[] };

/** The lists of a label that take one option: what a rule sets, or asks for. */
export const listsOf = (label: Label): Field[] => label.fields.filter((field) => field.selectionOptions && mostOf(field) === 1 && field.lifecycle.state === "PUBLISHED");

/** The options of a list that are published. */
export const optionsOf = (field: Field): Choice[] => (field.selectionOptions?.choices ?? []).filter((choice) => choice.lifecycle.state === "PUBLISHED");

/** A label, or one of its options, by name. */
export function labelSaid(labels: Label[], labelId: string, fieldId = "", choiceId = ""): string {
  const label = labels.find((each) => each.id === labelId);
  const choice = label?.fields.find((field) => field.id === fieldId)?.selectionOptions?.choices.find((each) => each.id === choiceId);
  return label ? (choice ? labelled(label.properties.title, choice.properties.displayName) : label.properties.title) : t("dlp.labelGone");
}

/** One test in a line. */
function testSaid(test: Test, { detectors, labels }: Known): string {
  const source = t(sources.find((each) => each.source === test.source)?.label ?? "dlp.source.all");
  const value = test.values[0] ?? "";
  const named: Record<string, () => string> = {
    matches_dlp_detector: () => typeName(value), matches_regex_detector: () => detectorName(detectors, value), matches_word_list: () => detectorName(detectors, value),
    is: () => labelSaid(labels, ...(value.split("/") as [string, string?, string?])),
    matches_mime_types: () => listed(test.values.map((each) => (each in fileKinds ? t(fileKinds[each]) : each))), equals: () => listed(test.values),
  };
  return `${source} — ${labelled(t(asks[test.function]), named[test.function]?.() ?? `‘${value}’`)}`;
}

/** A condition in words, its parts in brackets where they are joined otherwise. */
export function conditionSaid(expression: Expression, known: Known): string {
  if (expression.test) return testSaid(expression.test, known);
  const parts = (expression.of ?? []).map((each) => {
    const said = conditionSaid(each, known);
    return each.test || each.op === "not" ? said : `(${said})`;
  });
  return expression.op === "not" ? `NOT ${parts.join("")}` : parts.join(expression.op === "or" ? " OR " : " AND ");
}

/** Whether a condition has all its tests need. */
export function isWhole(expression: Expression): boolean {
  if (expression.test) return expression.test.values.length > 0 && expression.test.values.every((value) => value.trim());
  return (expression.of ?? []).every(isWhole);
}
