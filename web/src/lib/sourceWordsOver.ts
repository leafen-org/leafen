import { withDataSourceChange, type GraphDataSource, type GraphDataSourceWrite } from "@/contentGraph";
import { mergeTitleValues, type TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";

/*
 * A database's name and description are written with the words they were typed
 * on (a write's `base`). The server takes them while the database still says
 * those, and refuses them once another — a person, this one's other window, an
 * agent — wrote since (content_graph_source_words.go): they then go again over
 * what it says now, both one's words in them, by the one rule every typed
 * title goes by (titleMerge.ts).
 */

type Spans = GraphDataSource["titleSpans"];
export type SourceWords = Pick<GraphDataSource, "title" | "titleSpans" | "description" | "descriptionSpans">;

const wordsOf = (words: string | undefined, spans: Spans): TitleValue => ({ title: words ?? "", ...(spans?.length ? { spans: spans as TextSpan[] } : {}) });

/** The name and the description a database holds, as a write says it was typed on them. */
export const nameBase = (on: TitleValue): GraphDataSourceWrite["base"] => ({ title: on.title, ...(on.spans?.length ? { titleSpans: on.spans as Spans } : {}) });
export const descriptionBase = (on: TitleValue): GraphDataSourceWrite["base"] => ({ description: on.title, ...(on.spans?.length ? { descriptionSpans: on.spans as Spans } : {}) });

/** A write with its words put together with those the database holds now, and typed on them from here on. */
export function sourceWordsOver(write: GraphDataSourceWrite, held: SourceWords): GraphDataSourceWrite {
  const { base } = write;
  if (!base) return write;
  let over: GraphDataSourceWrite = write, on: GraphDataSourceWrite["base"] = {};
  if (base.title !== undefined && write.title !== undefined) {
    const now = wordsOf(held.title, held.titleSpans);
    const { title, spans } = mergeTitleValues(wordsOf(base.title, base.titleSpans), wordsOf(write.title, write.titleSpans), now, true);
    over = { ...over, title, titleSpans: (spans ?? []) as NonNullable<Spans> };
    on = { ...on, ...nameBase(now) };
  }
  if (base.description !== undefined && write.description !== undefined) {
    const now = wordsOf(held.description, held.descriptionSpans);
    const { title, spans } = mergeTitleValues(wordsOf(base.description, base.descriptionSpans), wordsOf(write.description, write.descriptionSpans), now, true);
    over = { ...over, description: title, descriptionSpans: spans as Spans };
    on = { ...on, ...descriptionBase(now) };
  }
  return { ...over, base: on };
}

/** A database as a write waiting here leaves it, others' words since in it too. */
export const withSourceWrite = <Source extends GraphDataSource>(source: Source, write: GraphDataSourceWrite): Source =>
  withDataSourceChange(source, sourceWordsOver(write, source));
