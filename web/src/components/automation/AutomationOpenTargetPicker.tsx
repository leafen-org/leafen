"use client";
import { outOfTrashIn, pagesByIdOf } from "@/lib/pageIndex";

import { useEffect, useMemo, useRef, useState } from "react";
import { api } from "@/api";
import { useTranslation } from "react-i18next";
import { ChevronDown } from "@/icons/leafen";
import { WarningFillIcon } from "@/icons/leafen/automationIcons";
import { viewDisplayName } from "@/components/database/databaseViewShared";
import { inlineDatabasePagesOf, pagesWithHeldDatabases } from "@/components/editor/inlineDatabasePages";
import { useProductPages } from "@/components/product/productPagesContext";
import { usePageNames } from "@/lib/pageNames";
import { newId } from "@/lib/ids";
import type { AutomationAction, DbView, Page } from "@/lib/types";
import type { Page as ListedPage } from "@/types";
import { publicHttpUrl } from "./automationActionModel";
import { formPlace, useChosenRowPage, type FoundForm } from "./automationOpenTargetChoices";
import { AutomationOpenTargetList } from "./AutomationOpenTargetList";
import { AutomationAddedPageWords } from "./AutomationAddedPageChoices";
import { chosenAddedPage, openAddedPage, type AutomationAddedPage } from "./automationStepResults";
import styles from "./automationActionEditor.module.css";
import chipStyles from "./automationHeadChip.module.css";
import { offeredFor } from "../../../../shared-web/src/foundFor";

type OpenAction = Extract<AutomationAction, { type: "open_page" | "open_form" | "open_url" }>;

/**
 * "페이지, 양식 또는 URL 열기": one action
 * whose chip, asking for a page, form or link (for a page after the first step) until one is chosen, opens a 280px
 * list (AutomationOpenTargetList) — a field to search or paste a link into, a link on a first step alone,
 * the workspace's pages under "페이지" with where each sits, the databases
 * their bodies hold among them, which the action opens alone, and database
 * rows — and under "폼" the forms the person opened lately, the latest first,
 * or, for the words typed, the forms found; a link pasted offers itself first. What is chosen makes the action a page's, a form's or
 * a link's, as saved ones already are. Under "이 자동화에서 검색" it offers the
 * page each earlier step adds, "❶ 페이지 추가됨" (automationStepResults.ts).
 */
export function AutomationOpenTargetPicker({ action, number, views, database, warn = false, steps = [], databaseTitle = () => "", onChange }: {
  action: OpenAction;
  number: number;
  /** Whether a missing choice shows red, and what it says. */
  warn?: boolean;
  /** The database's own form views, offered first; the workspace's others are searched for. */
  views: readonly DbView[];
  /** The database the actions belong to, as the editor decides it: its "이 페이지" and forms; none for a page's button. */
  database?: Page;
  /** The pages the steps before this one add, and a database's name for each. */
  steps?: readonly AutomationAddedPage[];
  databaseTitle?(databaseId: string): string;
  onChange(action: AutomationAction): void;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation("databaseView");
  const product = useProductPages();
  const pages = product?.pages;
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const pagesById = pagesByIdOf(pages ?? []);
  const inlineDatabases = product?.inlineDatabases;
  // The databases pages hold in their bodies are pages here too, each after its page, its block's ID the one
  // opened (inlineDatabasePagesOf) — a full-page one is listed as its page.
  const held = useMemo(() => inlineDatabasePagesOf(inlineDatabases, pagesById), [inlineDatabases, pagesById]);
  // None in the trash or under a page in it (outOfTrashIn).
  const listed = useMemo(() => {
    const outOfTrash = outOfTrashIn(pages ?? []);
    return pagesWithHeldDatabases(pages ?? [], held).filter((page) => outOfTrash(page));
  }, [held, pages]);
  const needle = query.trim().toLowerCase();
  const url = publicHttpUrl(query.trim()) ? query.trim() : "";
  // The workspace's forms the person can read, for the words typed while the list is open; with none typed, those
  // they opened lately (form_visits.go), each read for the words it was asked with.
  const [found, setFound] = useState<{ query: string; items: FoundForm[] }>({ query: "", items: [] });
  useEffect(() => {
    const session = product?.session, workspaceId = product?.workspaceId;
    if (!open || !session || !workspaceId) return;
    const controller = new AbortController();
    const asked = query.trim();
    const timer = window.setTimeout(() => {
      api.formViewPicker(session, workspaceId, asked, { signal: controller.signal, ...(asked ? {} : { opened: true, limit: OPENED_FORMS_READ }) })
        .then((result) => { if (!controller.signal.aborted) { rememberFormNames(result.items); setFound({ query: asked, items: result.items }); } }, () => undefined);
    }, asked ? 150 : 0);
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [open, product?.session, product?.workspaceId, query]);
  // A form of another database chosen keeps its name apart from what a search finds: read once by its view and
  // remembered, its chip names it while the editor opens again and while other words are typed.
  const otherFormId = action.type === "open_form" && !views.some((view) => view.id === action.viewId) ? action.viewId : "";
  const [, setNamed] = useState(0);
  useEffect(() => {
    const session = product?.session, workspaceId = product?.workspaceId;
    if (!otherFormId || chosenFormNames.has(otherFormId) || !session || !workspaceId) return;
    const controller = new AbortController();
    api.formViewPicker(session, workspaceId, "", { view: otherFormId, limit: 1, signal: controller.signal })
      .then((result) => { if (!controller.signal.aborted) { rememberFormNames(result.items); setNamed((count) => count + 1); } }, () => undefined);
    return () => controller.abort();
  }, [otherFormId, product?.session, product?.workspaceId]);
  const formName = (view: DbView) => formTitleOf(view) || viewDisplayName(view);
  const placeOfForm = (form: FoundForm) => formPlace(form, pagesById, held, (page) => pageNames.title(page));
  // With nothing typed, the forms opened lately, read for no words; for the words typed, the own database's forms come
  // first: those of its views on that database alone, a view of another source in the same block being that source's
  // form, found among the workspace's below. Each ends its place at its database (formPlace).
  const ownForms = !database || !needle ? [] : views.filter((view) => view.type === "form" && view.databaseId === database.id
    && formName(view).toLowerCase().includes(needle))
    .map((view) => {
      const read = found.items.find((form) => form.viewId === view.id);
      return { viewId: view.id, name: formName(view), databaseId: view.databaseId, where: read ? placeOfForm(read) : [pageNames.title(database)] };
    });
  // Those read for words while none are typed, or the opened ones while some are, wait for their own read.
  // Of those read for the words before, only the ones the words typed now still name: Enter picks the first.
  const listedForms = Boolean(found.query) === Boolean(needle)
    ? offeredFor({ words: found.query, all: found.items }, query, (form) => [viewDisplayName({ name: form.name, type: "form" })]) ?? [] : [];
  const forms = [...ownForms, ...listedForms.filter((form) => !ownForms.some((own) => own.viewId === form.viewId)).map((form) => ({
    viewId: form.viewId, name: viewDisplayName({ name: form.name, type: "form" }), databaseId: form.dataSourceId, where: placeOfForm(form),
  }))];
  const thisPage = t("openTargetThisPage");
  // "이 페이지" is the page a database's button or automation runs on; a page's
  // own button has none to offer.
  const thisPageShown = Boolean(database) && (!needle || thisPage.toLowerCase().includes(needle));
  // A row chosen here is named by the page it was chosen with; one chosen before, as the server reads it.
  const [rowChosen, setRowChosen] = useState<ListedPage | null>(null);
  const chosenId = action.type === "open_page" ? action.pageId : "";
  const listedPage = chosenId ? pagesById[chosenId] ?? held.get(chosenId) ?? (rowChosen?.id === chosenId ? rowChosen : undefined) : undefined;
  const rowRead = useChosenRowPage(product?.session, product?.workspaceId, chosenId && !listedPage ? chosenId : "");
  const chosenPage = listedPage ?? rowRead ?? undefined;
  const chosen = action.type === "open_page" ? (action.target === "trigger_page" ? thisPage
    : chosenPage ? pageNames.title(chosenPage) : "")
    : action.type === "open_form" ? (views.find((view) => view.id === action.viewId) ? viewDisplayName(views.find((view) => view.id === action.viewId)!)
      : chosenFormNames.get(action.viewId) ?? "")
      : action.url;
  const step = chosenAddedPage(action, steps);
  const close = () => { setOpen(false); setQuery(""); };
  // A page or form chosen in place of another keeps where it opens; the first opens
  // over the page, "중앙에서 보기", which it keeps when the step it names is let go of (automationStepResults.ts).
  const kept = action.type !== "open_url" ? action.openIn : undefined;
  const choose = (next: AutomationAction, rowPage?: ListedPage) => {
    if (rowPage) setRowChosen(rowPage);
    onChange(next.type === "open_page" || next.type === "open_form" ? { ...next, openIn: kept ?? "center_peek" } : next);
    close();
  };
  const id = action.id || newId();
  // Empty — nothing chosen, or the earlier step it named let go of — it asks for a page, form or link on the first
  // step and for a page on any later one, the same card's words changing as it moves.
  const empty = t(number === 1 ? "chooseOpenTarget" : "choosePage");
  return <>
    <button ref={button} type="button" className={`${styles.targetButton} ${chipStyles.chip}`} aria-label={t("openTargetForAction", { number })}
      aria-haspopup="dialog" aria-expanded={open} aria-invalid={warn || undefined}
      data-automation-open-target onClick={() => open ? close() : setOpen(true)}>
      {warn ? <WarningFillIcon size="tiny" aria-hidden="true" /> : null}
      {step ? <AutomationAddedPageWords step={step.step} /> : <span>{chosen || empty}</span>}<ChevronDown size="tiny" aria-hidden="true" />
    </button>
    {/* Too tall for the room below, it rises over its chip to show whole. */}
    {open && product?.session && product.workspaceId ? <AutomationOpenTargetList session={product.session} workspaceId={product.workspaceId}
      triggerRef={button} number={number} label={t("openTargetForAction", { number })} listed={listed} pagesById={pagesById}
      query={query} onQuery={setQuery} url={url} thisPage={thisPageShown ? thisPage : ""} forms={forms} action={action} id={id}
      added={{ pages: steps, chosen: step?.actionId, onPick: (page) => choose(openAddedPage(id, page)) }} databaseTitle={databaseTitle}
      onChoose={choose} onClose={close} /> : null}
  </>;
}

/** As many forms opened lately as one read asks for: the five shown, twenty more and twenty after (openTargetsShown). */
const OPENED_FORMS_READ = 45;

// The names of the workspace's forms read so far, by view: a chosen one's chip names it at once when the editor opens again.
const chosenFormNames = new Map<string, string>();
function rememberFormNames(forms: readonly FoundForm[]) {
  for (const form of forms) chosenFormNames.set(form.viewId, viewDisplayName({ name: form.name, type: "form" }));
}

/** A form view's own title, which names it where one is set. */
function formTitleOf(view: DbView): string {
  const form = view.config?.leafenForm as { title?: unknown } | undefined;
  return typeof form?.title === "string" ? form.title.trim() : "";
}
