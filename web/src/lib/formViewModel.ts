import type {
  DbProperty,
  FormConditionGroup,
  FormViewConfig,
  FormViewQuestion,
  PropertyConfig,
  PropertyType,
} from "./types";
import type { GraphProperty } from "@/contentGraph";
import { pageHref } from "@/lib/navigation";
import { serverUrl } from "@/lib/serverOrigin";
import { pagesAddress } from "./pagesAddressSpace.mjs";


const FORM_VIEW_WRITABLE_PROPERTY_TYPES = [
  "title",
  "rich_text",
  "number",
  "select",
  "multi_select",
  "status",
  "date",
  "checkbox",
  "url",
  "email",
  "phone",
  "person",
  "relation",
  "place",
  "files",
] as const satisfies readonly PropertyType[];

const writableTypes = new Set<PropertyType>(FORM_VIEW_WRITABLE_PROPERTY_TYPES);

export function isFormViewProperty(
  property: Pick<DbProperty, "type">,
): boolean {
  return writableTypes.has(property.type);
}

/**
 * A property a form offers as a question: one it answers, but not a status,
 * which a form neither makes a question of nor lists, as a status is the
 * team's to set, not the respondent's;
 * a status question an older form holds is still answered.
 */
export function isFormQuestionOffered(
  property: Pick<DbProperty, "type">,
): boolean {
  return property.type !== "status" && isFormViewProperty(property);
}

export function createFormQuestion(
  property: DbProperty,
  position: number,
): FormViewQuestion {
  return {
    id: `question:${property.id}`,
    propertyId: property.id,
    label: property.name || property.id,
    description: property.description ?? "",
    required: false,
    hidden: false,
    syncWithPropertyName: true,
    ...(property.type === "rich_text" ? { longAnswer: false } : {}),
    ...(property.type === "select" || property.type === "status" || property.type === "multi_select"
      ? { optionsDisplay: "list" as const }
      : {}),
    position,
  };
}

/**
 * A question for a property the database already has, picked from "기존 속성",
 * keeps its own name: renaming it leaves the property's, until "속성 이름과
 * 동기화" is turned on; a new question's property
 * takes its name.
 */
export function createExistingFormQuestion(property: DbProperty, position: number, asked: readonly FormViewQuestion[] = []): FormViewQuestion {
  const made = createFormQuestion(property, position);
  return { ...made, id: freeQuestionId(made.id, asked), syncWithPropertyName: false };
}

/**
 * A new question's ID told apart from a question's that kept it as it was
 * moved to another property: the title's question turned to a kind of its own
 * ("질문 유형") keeps the ID named for the title, and the title asked anew was
 * refused with it, two questions under one ID. The same for whoever adds it
 * (the server's freeFormQuestionID), so two people's additions are one question.
 */
function freeQuestionId(id: string, asked: readonly FormViewQuestion[]) {
  let free = id;
  for (let next = 2; asked.some((question) => question.id === free); next += 1) free = `${id}:${next}`;
  return free;
}

/**
 * A question in step with its property is named by it, unless it keeps its
 * own name: renaming the property leaves that, while renaming the question
 * still renames the property ("Title" over the property "이름", then
 * "PropA", sync on).
 */
export function formQuestionLabel(
  question: FormViewQuestion,
  property: Pick<DbProperty, "id" | "name"> | undefined,
) {
  return question.syncWithPropertyName && !question.ownLabel
    ? property?.name || property?.id || question.label
    : question.label;
}

export function formHref(token: string) {
  return pagesAddress(`/form/${encodeURIComponent(token)}`);
}

/**
 * Where "양식 편집" goes: the form's view in its database, at the database's
 * own address with the view (/p/<database>?v=<view>), as a view link names
 * it, never the page holding it with the view (which still opens it for
 * older links). A place that names no database goes to its page.
 */
export function formEditHref(place: { pageId: string; databaseId?: string; viewId: string }) {
  return pageHref(place.databaseId || place.pageId, new URLSearchParams({ v: place.viewId }));
}

export function absoluteFormUrl(token: string) {
  const href = formHref(token);
  return typeof window === "undefined" ? href : serverUrl(href);
}

/** A database's property as its form reads it, at `position` among them. */
export function graphPropertyForForm(property: GraphProperty, position: number): DbProperty {
  const description = typeof property.config.description === "string"
    ? property.config.description
    : undefined;
  return {
    id: property.id,
    databaseId: property.dataSourceId,
    name: property.name,
    ...(description ? { description } : {}),
    type: property.type,
    config: property.config as PropertyConfig,
    position,
    ...(property.publicOrder !== undefined ? { publicOrder: property.publicOrder } : {}),
  };
}

/** A question takes a condition group when its answer is a choice or a checkbox. */
export function formQuestionTakesCondition(type: PropertyType | undefined) {
  return type === "select" || type === "status" || type === "multi_select" || type === "checkbox";
}

/** Whether a group's questions are asked, from the answer to its source; the server decides the same (formConditionMet). */
function formConditionMet(group: FormConditionGroup, answer: unknown) {
  if (group.checked !== undefined) return (answer === true) === group.checked;
  const wanted = group.optionIds ?? [];
  if (!wanted.length) return false;
  const chosen = Array.isArray(answer) ? answer : typeof answer === "string" ? [answer] : [];
  return group.matchAll ? wanted.every((id) => chosen.includes(id)) : wanted.some((id) => chosen.includes(id));
}

/** The questions a respondent is asked, given the answers so far: shown ones with every group above them holding. */
export function formAskedQuestions(form: Pick<FormViewConfig, "questions" | "conditionGroups">, values: Record<string, unknown>) {
  const groups = new Map((form.conditionGroups ?? []).map((group) => [group.id, group]));
  const questions = new Map(form.questions.map((question) => [question.id, question]));
  const holds = (question: FormViewQuestion): boolean => {
    for (let at: FormViewQuestion | undefined = question, depth = 0; at?.conditionGroupId && depth <= form.questions.length; depth += 1) {
      const group = groups.get(at.conditionGroupId);
      const source = group && questions.get(group.sourceQuestionId);
      if (!group || !source || !formConditionMet(group, values[source.propertyId])) return false;
      at = source;
    }
    return true;
  };
  return form.questions.filter((question) => !question.hidden && holds(question));
}

export type FormQuestionNode = { question: FormViewQuestion; groups: FormGroupNode[] };
export type FormGroupNode = { group: FormConditionGroup; nodes: FormQuestionNode[] };

/** The questions as the builder lays them out: each with its groups, and theirs in them. */
export function formQuestionTree(form: Pick<FormViewConfig, "questions" | "conditionGroups">): FormQuestionNode[] {
  const groups = form.conditionGroups ?? [];
  const known = new Set(groups.map(({ id }) => id));
  const nodeOf = (question: FormViewQuestion, path: ReadonlySet<string>): FormQuestionNode => ({
    question,
    groups: path.has(question.id) ? [] : groups.filter((group) => group.sourceQuestionId === question.id).map((group) => ({
      group,
      nodes: form.questions.filter((item) => item.conditionGroupId === group.id).map((item) => nodeOf(item, new Set([...path, question.id]))),
    })),
  });
  return form.questions.filter((question) => !question.conditionGroupId || !known.has(question.conditionGroupId))
    .map((question) => nodeOf(question, new Set()));
}

/** The form holding this layout: a group's questions right after their source, numbered in that order. */
export function formFromTree(form: FormViewConfig, tree: readonly FormQuestionNode[]): FormViewConfig {
  const questions: FormViewQuestion[] = [];
  const conditionGroups: FormConditionGroup[] = [];
  const walk = (nodes: readonly FormQuestionNode[], groupId?: string) => {
    for (const { question, groups } of nodes) {
      const { conditionGroupId: _old, ...rest } = question;
      questions.push({ ...rest, ...(groupId ? { conditionGroupId: groupId } : {}), position: questions.length } as FormViewQuestion);
      for (const { group, nodes: inner } of groups) {
        conditionGroups.push(group);
        walk(inner, group.id);
      }
    }
  };
  walk(tree);
  const { conditionGroups: _old, ...rest } = form;
  return { ...rest, questions, ...(conditionGroups.length ? { conditionGroups } : {}) };
}

/** The layout with a question taken out, and its node with whatever groups it heads. */
export function formTreeWithout(tree: readonly FormQuestionNode[], id: string): { tree: FormQuestionNode[]; taken: FormQuestionNode | null } {
  let taken: FormQuestionNode | null = null;
  const strip = (nodes: readonly FormQuestionNode[]): FormQuestionNode[] => nodes.flatMap((node) => {
    if (node.question.id === id) {
      taken = node;
      return [];
    }
    return [{ ...node, groups: node.groups.map((entry) => ({ ...entry, nodes: strip(entry.nodes) })) }];
  });
  return { tree: strip(tree), taken };
}

/** The layout with one group's questions changed, wherever it sits. */
export function formTreeMapGroups(tree: readonly FormQuestionNode[], change: (entry: FormGroupNode) => FormGroupNode | null): FormQuestionNode[] {
  return tree.map((node) => ({
    ...node,
    groups: node.groups.flatMap((entry) => {
      const next = change({ ...entry, nodes: formTreeMapGroups(entry.nodes, change) });
      return next ? [next] : [];
    }),
  }));
}

/** The layout with one question changed, wherever it sits; it may become several at its place. */
export function formTreeReplace(tree: readonly FormQuestionNode[], id: string, change: (node: FormQuestionNode) => FormQuestionNode[]): FormQuestionNode[] {
  return tree.flatMap((node) => node.question.id === id ? change(node) : [{
    ...node,
    groups: node.groups.map((entry) => ({ ...entry, nodes: formTreeReplace(entry.nodes, id, change) })),
  }]);
}

/** Where a question goes among those of its level: a step either way, their first or last place, or beside one of them. */
export type FormQuestionMove = -1 | 1 | "first" | "last" | { beside: string; side: "before" | "after" };

/** Where a question stands among those of its level: after the one before it, or first; none where it isn't in the layout. */
export function formQuestionPlace(tree: readonly FormQuestionNode[], id: string): FormQuestionMove | undefined {
  const index = tree.findIndex((node) => node.question.id === id);
  if (index >= 0) return index ? { beside: tree[index - 1].question.id, side: "after" } : "first";
  for (const { nodes } of tree.flatMap(({ groups }) => groups)) {
    const place = formQuestionPlace(nodes, id);
    if (place) return place;
  }
  return undefined;
}

/** The layout with a question moved, its condition groups with it, among the questions of its level; the same layout where it has no such place or is there already. */
export function formTreeMoved(tree: readonly FormQuestionNode[], id: string, to: FormQuestionMove): FormQuestionNode[] {
  const index = tree.findIndex((node) => node.question.id === id);
  if (index < 0) return tree.map((node) => ({ ...node, groups: node.groups.map((entry) => ({ ...entry, nodes: formTreeMoved(entry.nodes, id, to) })) }));
  const rest = tree.filter((_, at) => at !== index);
  const beside = typeof to === "object" ? rest.findIndex((node) => node.question.id === to.beside) : 0;
  const place = typeof to === "object" ? beside + (to.side === "after" ? 1 : 0) : to === "first" ? 0 : to === "last" ? rest.length : index + to;
  if (beside < 0 || place < 0 || place > rest.length) return [...tree];
  rest.splice(place, 0, tree[index]);
  return rest;
}

/**
 * The layout with one question asking for another property, or turned to
 * another kind (`moved`): without what only the kind before offers, and with
 * its condition groups choosing nothing yet where an answer of the new kind
 * can be read (`reads`); where none can they go, their questions staying as
 * questions after it.
 */
export function formTreeWithKind(tree: readonly FormQuestionNode[], id: string, moved: Partial<FormViewQuestion>, reads: boolean): FormQuestionNode[] {
  return formTreeReplace(tree, id, (node) => {
    const { longAnswer: _long, optionsDisplay: _display, maxSelections: _most, includeEndDate: _end, includeTime: _time, checkboxLabel: _box, ...rest } = node.question;
    const question = { ...rest, ...moved } as FormViewQuestion;
    return reads ? [{ question, groups: node.groups.map(({ group, nodes }) => ({ group: { id: group.id, sourceQuestionId: group.sourceQuestionId }, nodes })) }]
      : [{ question, groups: [] }, ...node.groups.flatMap(({ nodes }) => nodes)];
  });
}

/** Whether a question's property fixes how many it takes: a relation of one page ("제한"). */
export function formQuestionMostFixed(property: { type: string; config?: unknown }) {
  return property.type === "relation" && (property.config as { limit?: unknown } | null | undefined)?.limit === 1;
}

/**
 * The most answers a question takes: its own most, held to its relation's
 * own limit — a relation of one page takes one, its "최대 선택 항목 수" set
 * at 1.
 */
export function formQuestionMostSelections(question: { maxSelections?: number }, property: { type: string; config?: unknown }) {
  return formQuestionMostFixed(property) ? 1 : question.maxSelections;
}
