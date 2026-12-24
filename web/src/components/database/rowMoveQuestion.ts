import { i18next } from "@/i18n";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { joinSentences, listed } from "@/lib/sentenceGap";
import { confirmAction } from "../ConfirmActionDialog";
import type { DatabaseRowMoveDrop } from "./DatabaseRowMenu";

/**
 * The values a row's move to another database takes away for good, the only
 * ones it asks about: the server keeps what the new database can't hold — a
 * status it has no option for, the item the row was under, its dependencies —
 * for the row's way back, so undoing the move, or moving it back, brings them
 * back (internal/app/database_row_page_move_kept.go), and a question before
 * them would only stand in the way. A server that doesn't say they come back
 * is an older one, which keeps none.
 */
export function rowMoveLosses(dropped: readonly DatabaseRowMoveDrop[]): DatabaseRowMoveDrop[] {
  return dropped.filter(({ comesBack }) => !comesBack);
}

/**
 * What a row's move to another database asks before values go for good
 * (rowMoveLosses), in every window that asks it: the line over their
 * properties, naming the database the row goes to as its list of places does,
 * and a line saying undoing the move brings none of them back.
 */
export function rowMoveQuestion(place: string, lost: readonly DatabaseRowMoveDrop[]): { body: string; staysGone: string } {
  return {
    body: i18next.t("rowMenu:moveConfirm.body", { title: place || untitledPageDisplayTitle("database") }),
    staysGone: i18next.t("rowMenu:moveConfirm.staysGone", { names: listed(lost.map(({ name }) => name)) }),
  };
}

/** Asks it, on that card, only where values go for good; true to move. */
export const askRowMove = (place: string) => async (dropped: readonly DatabaseRowMoveDrop[]): Promise<boolean> => {
  const lost = rowMoveLosses(dropped);
  return !lost.length || await confirmAction(rowMoveConfirm(place, lost));
};

/** The same question on a card in the middle, the properties after the line. */
export function rowMoveConfirm(place: string, lost: readonly DatabaseRowMoveDrop[]) {
  const { body, staysGone } = rowMoveQuestion(place, lost);
  return { message: joinSentences([body, listed(lost.map(({ name }) => name))]), detail: staysGone,
    confirmLabel: i18next.t("rowMenu:moveConfirm.confirm") };
}
