import type { GraphOperation } from "@/contentGraph";
import { graphWireErrorCodes } from "@/contentGraphWire.generated";
import { databaseMutationErrorCodes } from "@/databaseMutationWire.generated";
import { enterpriseDLPErrorCodes } from "@/enterpriseDLPWire.generated";
import { authenticatedProductErrorMessage } from "@/lib/authenticatedProductErrors";
import type { ProductStatusSink } from "@/lib/productStatus";
import { databaseSourcesRefusalReason } from "@/lib/databaseSourcesRefusal";
import { pageInsideRefusalWords, takeBackPagesTold } from "@/lib/pagesKeptFromTrash";
import { propertyWriteRefusalReason } from "@/lib/propertyWriteRefusal";
import { errorField } from "@/lib/errorField";
import { i18next } from "@/i18n";
import { joinSentences } from "@/lib/sentenceGap";
import { sayWithWrittenWords, wordsTypedIn } from "@/lib/writtenWordsCopy";

// Pages whose block change was refused for the text written with it, and
// when: a change made on top of it (a line split from the refused one) is
// refused next for what it builds on, the same refusal again.
const textRefusedAt = new Map<string, number>();
// Pages whose new database was kept for what it holds: its data source's
// deletion, sent after the refused link, is refused next as the same.
const filledRefusedAt = new Map<string, number>();
const FOLLOWING_REFUSAL_MS = 10_000;

/**
 * Says why the server refused a change of a page's content, unless another
 * says it: a block change the organization's DLP policy refused for the text
 * written with it (its words) is said by the page's room, which sends that
 * text next and is refused it, offering what was written to copy
 * (onDLPRefusedEdits), and so are the changes refused after it for what they
 * built on it — said here too, one refusal showed two notices (2026-11-15).
 * A property change says why (propertyWriteRefusal.ts), and so does a source
 * a database doesn't take (databaseSourcesRefusal.ts), and a button's Slack
 * step whose connection or channel this server hasn't. A value typed in one
 * cell, and what a paste or a fill wrote in several rows, is offered to copy
 * with the reason: the screen shows the rows as the server holds them next.
 * So are the words of a simple table's cells and a caption's. A page inside
 * this one that the person may not edit says so, the notice that it went to
 * the trash taken back (pagesKeptFromTrash.ts).
 */
export function sayGraphChangeRefusal(say: ProductStatusSink, error: unknown, operations?: readonly GraphOperation[], wordsRode = false, pageId = "") {
  const code = errorField(error, "code");
  takeBackPagesTold(operations);
  if (wordsRode && code === enterpriseDLPErrorCodes.policyBlocked) {
    if (pageId) textRefusedAt.set(pageId, performance.now());
    return;
  }
  if (pageId && code === graphWireErrorCodes.databaseFilled) filledRefusedAt.set(pageId, performance.now());
  const refusedAt = code === graphWireErrorCodes.referenceInvalid ? textRefusedAt.get(pageId)
    : code === databaseMutationErrorCodes.conflict ? filledRefusedAt.get(pageId) : undefined;
  if (refusedAt !== undefined && performance.now() - refusedAt < FOLLOWING_REFUSAL_MS) return;
  const reason = propertyWriteRefusalReason(error, operations) || databaseSourcesRefusalReason(error)
    || (code === graphWireErrorCodes.slackStepUnusable ? i18next.t("databaseView:slackStepUnusable") : "")
    || pageInsideRefusalWords(error, pageId, operations) || authenticatedProductErrorMessage(error, "contentGraphUpdate");
  const typed = typedInCells(operations);
  if (typed.size) sayWithWrittenWords(joinSentences([reason, i18next.t("syncStatusBadge:lockRefusedKept")]), typed);
  else say(reason, "error");
}

// What the cells sent, typed or pasted there.
function typedInCells(operations: readonly GraphOperation[] = []): ReadonlyMap<string, string> {
  return operations.every(({ kind }) => kind === "upsertRow" || kind === "upsertBlock") ? wordsTypedIn({ kind: "content_graph_mutation", operations }) : new Map();
}
