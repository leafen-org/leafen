import { linkedDatabaseName } from "@/components/editor/databaseTitles";
import { nameTypedForPage } from "@/lib/databaseNamesKept";
import { blockNameSpans, type InlineDatabasePage } from "@/lib/inlineDatabaseFullPage";
import { pageGoesByMadeName } from "@/lib/pageTitle";
import type { TextSpan } from "@/lib/types";
import type { Page } from "@/types";
import type { DatabaseDescriptionSource } from "./DatabaseDescription";
import type { PagePresentationChange } from "./pagePresentation";

/**
 * A full-page database its page's title names keeps that name, with its
 * formatting, on its block, and the page takes its words from there in the
 * same change (database_page_name_spans.go): the name's spans as the page's
 * title spells them, and how a name typed over them is written — shown in
 * the page list at once (`show`, nameTypedForPage), a linked one's erased
 * as the name it goes by again (`madeName`), as the server reads it.
 */
export function databasePageNameWrite(page: Page, description: DatabaseDescriptionSource | undefined, show?: (page: Page) => void) {
  const pageName = description?.pageName;
  const spans = pageName ? blockNameSpans(pageName.spans, page.title) : undefined;
  const write = pageName?.onSpansChange ? (title: string, typed: TextSpan[] = []) => {
    const written = pageName.onSpansChange?.(typed.length ? typed : title ? [{ text: title }] : []);
    nameTypedForPage(page, title || page.madeName || "", typed, written, show);
  } : undefined;
  return { spans, write };
}

/**
 * What a linked database's name fields show while it has no name of its own
 * — its peek's title, the rename box under the top bar's piece of it — the
 * name it goes by ("〈source〉 보기"), as Notion's (seen 2026-12-07 in Chrome:
 * those boxes empty, that name their placeholder): its source's as it is
 * now, as the server reads it (`madeName`), else as its block keeps it,
 * else as its source is named here.
 */
function madeNamePlaceholder(page: Page, description: DatabaseDescriptionSource): string | undefined {
  if (page.madeName) return page.madeName;
  if (description.generatedPageTitle) return description.generatedPageTitle;
  return description.source ? linkedDatabaseName(undefined, description.source.title) : undefined;
}

/**
 * A linked database's own page heads itself as the database opened alone
 * does — its icon and, once it has one, its name over "↗ 〈source〉" — as
 * Notion's (seen 2026-10-15: turned into a page, it is the same database).
 * The name it was made with ("〈source〉 보기", generatedPageTitle) is no
 * name of its own: the page goes by it in its window, path and lists, its
 * head shows no large name till one is given — on its full page and in a
 * peek alike, one head (PageView, PagePeek), as Notion's full page and its
 * side peek (seen 2026-12-07, twice in Chrome: the peek's large title empty,
 * the made name only its placeholder while the caret was in it, gone once
 * it left; a name given shows as its large title). A name typed in its
 * rename box names the page at each key (`onTitleTyped`), the made name
 * again once the box is emptied, as Notion's tab and path (seen 2026-12-07
 * in Chrome). Undefined for any other page.
 */
export function linkedDatabasePageHead(page: Page, description: DatabaseDescriptionSource | undefined,
  name: ReturnType<typeof databasePageNameWrite>,
  writes: { onTitleChange(title: string): unknown; onTitleTyped?(title: string): void; onPresentationChange(change: PagePresentationChange): unknown }): InlineDatabasePage | undefined {
  if (!description?.linked) return undefined;
  const madeName = pageGoesByMadeName(page, description.generatedPageTitle);
  const write = name.write;
  return {
    blockId: "", title: madeName ? "" : page.title, linked: true, windowTitle: page.title,
    placeholder: madeNamePlaceholder(page, description),
    titleSpans: madeName ? undefined : name.spans as InlineDatabasePage["titleSpans"],
    icon: { icon: page.icon ?? "", iconType: (page.iconType ?? "none") as InlineDatabasePage["icon"]["iconType"], workspaceId: page.workspaceId },
    cover: page.cover ?? "", coverPosition: page.coverPosition ?? 50, href: "",
    onTitleChange: write ? (title, spans) => write(title, spans as TextSpan[] | undefined) : (title) => void writes.onTitleChange(title),
    // Typed empty, it goes by its made name again, as written (databasePageNameWrite).
    onTitleShown: writes.onTitleTyped ? (title) => writes.onTitleTyped?.(title || page.madeName || "") : undefined,
    onIconChange: (icon) => void writes.onPresentationChange(icon),
  };
}
