import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { isPageVerificationExpired, isPageVerified } from "@/lib/pageVerification";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { useProductToast } from "@/lib/productToast";
import { useRedrawAt } from "@/lib/useRedrawAt";
import type { Session } from "@/types";
import type { PageVerificationInput } from "@/wikiWire.generated";

/** A page's verification as a page carries it, or a database's on a page. */
export type PageVerificationFields = {
  id: string;
  /** Its workspace, whose people its owners are picked from. */
  workspaceId?: string;
  /** A database opened as its own page: its block on the page `id` names. */
  databaseBlockId?: string;
  wikiRevision?: number;
  verifiedAt?: string | null;
  verifiedBy?: string | null;
  verificationExpiresAt?: string | null;
};

export type PageVerificationChange = {
  wikiRevision: number;
  verifiedAt: string;
  verifiedBy: string;
  verificationExpiresAt: string;
};

/**
 * How a page its database's Verification property verifies changes from
 * its "인증됨" menu: as that value and its Owner's, written as their cells
 * write them (rowPageVerificationValues.ts), so the cells under it and the
 * badge show the change at once. Without its Owner's, its owners stay as they
 * are.
 */
export type PageVerificationValues = {
  /** Verifies it again from now, until `expiresAt` or indefinitely. */
  verify(expiresAt?: string): void;
  /** Takes its verification away, its owners kept. */
  unverify(): void;
  /** Names its owners; resolves false where the write was refused. */
  setOwners?(owners: string[]): Promise<boolean>;
};

/** Where a page's verification stands: none, verified, or run out, which the page keeps to say so. */
export type PageVerificationStanding = "none" | "verified" | "expired";

/** Where a page's verification stands now, drawn again as it runs out with the page open. */
export function usePageVerificationStanding({ verifiedAt, verificationExpiresAt }: Partial<Pick<PageVerificationFields, "verifiedAt" | "verificationExpiresAt">>): PageVerificationStanding {
  useRedrawAt(verifiedAt ? verificationExpiresAt : null);
  const fields = { verifiedAt, verificationExpiresAt };
  return isPageVerified(fields) ? "verified" : isPageVerificationExpired(fields) ? "expired" : "none";
}

// A page's verification writes go one after another, each on the revision
// the one before it was answered with, and a press doesn't wait for them.
const verificationLanes = new Map<string, { tail: Promise<unknown>; revision: number; turn: number }>();

function verificationOf(page: PageVerificationFields): PageVerificationChange {
  return { wikiRevision: page.wikiRevision ?? 0, verifiedAt: page.verifiedAt ?? "", verifiedBy: page.verifiedBy ?? "",
    verificationExpiresAt: page.verificationExpiresAt ?? "" };
}

/**
 * A verification change shows at once (a press answers on the next frame)
 * and goes to the server behind it; the answer
 * takes its place, and a refused one puts back what the page showed before
 * and says why, in its menu while that is open and in a toast: what holds
 * the page first — in the trash, or locked — with what to do, as every
 * refused change says it (heldRefusalReason), else that it couldn't change.
 */
export function useVerificationWrite(
  session: Session,
  page: PageVerificationFields,
  onChange?: (change: PageVerificationChange) => void,
) {
  const { t } = useTranslation("pageHeader");
  const { notify } = useProductToast();
  // Why the last change was refused, said in the menu; "" while none was.
  const [failed, setFailed] = useState("");
  // The newest owner of the change: an answer comes after the press's screen.
  const latest = useRef(onChange);
  latest.current = onChange;
  const write = (input: Omit<PageVerificationInput, "expectedRevision">, revision: number, shown?: PageVerificationChange) => {
    const key = `${page.id}:${page.databaseBlockId ?? ""}`;
    const before = verificationOf(page);
    const lane = verificationLanes.get(key) ?? { tail: Promise.resolve(), revision: 0, turn: 0 };
    const turn = lane.turn + 1;
    setFailed("");
    if (shown) onChange?.(shown);
    const sent = lane.tail.then(() => {
      const expectedRevision = Math.max(revision, verificationLanes.get(key)?.revision ?? 0);
      return page.databaseBlockId
        ? api.writeDatabaseVerification(session, page.id, page.databaseBlockId, { ...input, expectedRevision })
        : api.writePageVerification(session, page.id, { ...input, expectedRevision });
    });
    verificationLanes.set(key, { tail: sent.catch(() => undefined), revision: lane.revision, turn });
    return sent.then((result) => {
      const now = verificationLanes.get(key);
      if (now) now.revision = Math.max(now.revision, result.revision);
      latest.current?.({
        wikiRevision: result.revision,
        verifiedAt: result.verifiedAt,
        verifiedBy: result.verifiedBy,
        verificationExpiresAt: result.verificationExpiresAt,
      });
      return result;
    }, (error: unknown) => {
      const said = heldRefusalReason(error) || t("verify.failed");
      // A change pressed after it decides what shows.
      if (verificationLanes.get(key)?.turn === turn) {
        if (shown) latest.current?.(before);
        notify(said, "error");
      }
      setFailed(said);
      return null;
    });
  };
  return { failed, write };
}

/**
 * A database page's verification, read for the page as its row page opens:
 * the page's "Verified", and its "Verify" for someone who can edit it. A
 * wiki's page is verified with its wiki's Verification property instead.
 */
export function readVerification(session: Session, page: Pick<PageVerificationFields, "id" | "databaseBlockId">, signal: AbortSignal) {
  return page.databaseBlockId
    ? api.readDatabaseVerification(session, page.id, page.databaseBlockId, signal)
    : api.readPageVerification(session, page.id, signal);
}
