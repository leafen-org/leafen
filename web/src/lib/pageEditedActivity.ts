import { useEffect, useState } from "react";
import { api } from "@/api";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { listPageHistoryVersions, readPageBlockLastEdit } from "@/lib/pageHistoryService";
import { editorName } from "@/lib/peopleDirectory";
import { pageEditTime } from "@/lib/pageEditedHere";
import type { Page, Session } from "@/types";

export type EditedFootPerson = { id: string | null; name: string; at?: string | null };
/** Who edited a page last and who made it, for the panel its menu's foot opens. */
export type EditedFootActivity = { editor: EditedFootPerson; creator?: EditedFootPerson };

/**
 * Whether a page's activity — who edited it last and who made it, the card
 * under the bar's edited time and beside a menu's foot — is shown to its
 * reader at all: to the workspace's own people (its owner and members,
 * whatever they may do on the page), never to its guests, one allowed to
 * edit it too, as Notion's (seen 2026-11-28 in Chrome at 1440, dpr 1, two
 * tabs at different times each, nothing in the page before the pointer: the
 * owner's edited time took the card on a page, a row's page opened whole
 * and a database opened alone; a guest allowed to edit, to comment or to
 * read had none, and a guest who edits none beside the "⋯" foot either; a
 * member reading a page shared with them had the card, seen by an earlier
 * worker in two tabs). Updates follow their own rule (opensPageUpdates).
 */
export function pageActivityShown(guest: boolean): boolean {
  return !guest;
}

/** The same for the reader of a page in `workspaceId`, else in the workspace open now. */
export function usePageActivityShown(workspaceId?: string): boolean {
  return useProductPagesSelect((pages) => pageActivityShown(
    pages?.workspaces?.find(({ id }) => id === (workspaceId ?? pages.workspaceId))?.guest === true));
}

/** A page's last editor and maker, as its menus' feet show them (Notion, seen 2026-10-20). */
export function pageEditedActivity(page: {
  id?: string; lastEditedBy?: string | null; createdBy?: string | null; updatedAt?: string | null; createdAt?: string | null;
}, currentUserId: string): EditedFootActivity {
  // Its last edit as last known, one made here after the list's (lib/pageEditedHere.ts).
  const edited = pageEditTime({ id: page.id, updatedAt: page.updatedAt ?? undefined, lastEditedBy: page.lastEditedBy ?? undefined });
  const editorId = edited.lastEditedBy || page.createdBy || null;
  return {
    editor: { id: editorId, name: editorName(editorId, currentUserId), at: edited.updatedAt ?? page.updatedAt },
    creator: page.createdBy ? { id: page.createdBy, name: editorName(page.createdBy, currentUserId), at: page.createdAt } : undefined,
  };
}

/**
 * The connection a page's last edit came through; an integration's names the
 * edit alone. `maker` is the integration that made the page and who it made
 * it as, which Notion's activity names as its maker alone too (seen 2026-11-05).
 */
export type PageLastEditVia = { name: string; integration: boolean; maker?: { actorId: string; name: string } };

/**
 * The connection a page's last edit came through, "" for one made in the
 * app, read as a menu that names the last editor opens: Notion names it
 * beside the person there ("나 · 〈연결〉와(과)", seen 2026-10-29). Every edit
 * makes or extends a version that names its connection, one through another
 * connection never extending it (page_history_connections.go), so the
 * page's newest version is its last edit — taken only when it is that
 * editor's.
 */
export function usePageLastEditVia(session: Session | undefined, pageId: string, editorId: string | null, enabled: boolean): PageLastEditVia {
  const [via, setVia] = useState<PageLastEditVia & { key: string }>({ key: "", name: "", integration: false });
  const key = `${pageId}\u0000${editorId ?? ""}`;
  useEffect(() => {
    if (!enabled || !editorId || !session) return undefined;
    const controller = new AbortController();
    void listPageHistoryVersions(session, pageId, { limit: 1, signal: controller.signal }).then((list) => {
      const last = list.versions[0];
      const own = last && last.actorId === editorId;
      const made = list.creation?.connectionKind === "integration" && list.creation.connectionName ? list.creation : undefined;
      if (!controller.signal.aborted) setVia({ key, name: own ? last.connectionName ?? "" : "", integration: Boolean(own && last.connectionKind === "integration"),
        ...(made ? { maker: { actorId: made.actorId, name: made.connectionName ?? "" } } : {}) });
    }, () => undefined);
    return () => controller.abort();
  }, [editorId, enabled, key, pageId, session]);
  return enabled && via.key === key ? { name: via.name, integration: via.integration && via.name !== "", ...(via.maker ? { maker: via.maker } : {}) } : { name: "", integration: false };
}

/**
 * A page's last edit as its menu's foot shows it, read again from the server
 * when the menu opens: an edit made elsewhere (an agent, another person)
 * reaches the open text at once but not the page's own fields, which Notion's
 * foot shows at once (seen 2026-11-07: an API edit read 12:11 three seconds on;
 * Leafen's foot kept the minute before for tens of seconds).
 */
export function usePageLastEdit(session: Session | undefined, page: Pick<Page, "id" | "updatedAt" | "lastEditedBy">, enabled: boolean) {
  const [read, setRead] = useState<{ id: string; updatedAt?: string; lastEditedBy?: string; imported?: Pick<Page, "importedCreatedBy" | "importedLastEditedBy"> } | null>(null);
  useEffect(() => {
    if (!enabled || !session) return undefined;
    const controller = new AbortController();
    void api.readPage(session, page.id, controller.signal).then((fresh) => {
      if (!controller.signal.aborted) setRead({ id: page.id, updatedAt: fresh.updatedAt, lastEditedBy: fresh.lastEditedBy,
        imported: { importedCreatedBy: fresh.importedCreatedBy, importedLastEditedBy: fresh.importedLastEditedBy } });
    }, () => undefined);
    return () => controller.abort();
  }, [enabled, page.id, session]);
  // The list's, or one made here after it (lib/pageEditedHere.ts); a Notion
  // person or integration a migration kept stands for its account where the
  // page is as the migration left it (notion_imported_authors.go).
  const listed = pageEditTime(page);
  const newer = read?.id === page.id && read.updatedAt && (!listed.updatedAt || Date.parse(read.updatedAt) > Date.parse(listed.updatedAt));
  const imported = read?.id === page.id ? read.imported : undefined;
  const last = newer ? { updatedAt: read.updatedAt, lastEditedBy: read.lastEditedBy || listed.lastEditedBy } : { updatedAt: listed.updatedAt, lastEditedBy: listed.lastEditedBy };
  return { ...last, ...(imported?.importedLastEditedBy ? { lastEditedBy: imported.importedLastEditedBy } : {}),
    ...(imported?.importedCreatedBy ? { createdBy: imported.importedCreatedBy } : {}) };
}

/**
 * An inline database's own last edit, opened alone: its block's, as its block
 * menu's foot names it, never its page's — Notion's database opened alone
 * heads its "⋯" foot and its bar's edited time with the database's edit (seen
 * 2026-12-06 in Chrome 1440, two tabs: "오전 10:25" and "45분 전 편집" while
 * its page read "오전 10:23", "47분 전 편집"), which someone it alone is shared
 * with reads too. Null until read, and for a page read whole.
 */
export function useDatabaseLastEdit(session: Session | undefined, pageId: string, databaseBlockId: string | undefined, enabled: boolean) {
  const [read, setRead] = useState<{ key: string; updatedAt?: string; lastEditedBy?: string; via: PageLastEditVia } | null>(null);
  const key = `${pageId}\u0000${databaseBlockId ?? ""}`;
  useEffect(() => {
    if (!enabled || !session || !databaseBlockId) return undefined;
    const controller = new AbortController();
    void readPageBlockLastEdit(session, pageId, [databaseBlockId], controller.signal).then((edit) => {
      // Never changed since it was made, its maker and when.
      const at = edit.editedAt || edit.createdAt, editor = edit.editedAt ? edit.editorId : edit.creatorId;
      const via = edit.editedAt ? edit.editorVia : edit.creatorVia, kind = edit.editedAt ? edit.editorViaKind : edit.creatorViaKind;
      if (!controller.signal.aborted) setRead({ key, updatedAt: at ? new Date(at).toISOString() : undefined, lastEditedBy: editor || undefined,
        via: { name: via ?? "", integration: kind === "integration" && Boolean(via) } });
    }, () => undefined);
    return () => controller.abort();
  }, [databaseBlockId, enabled, key, pageId, session]);
  return databaseBlockId && read?.key === key ? read : null;
}

/**
 * The last edit a page's "⋯" foot names: the page's (usePageLastEdit), or
 * for an inline database opened alone, the database's own
 * (useDatabaseLastEdit) — with who made it and the connection it came through.
 */
export function useMenuLastEdit(session: Session | undefined, page: Pick<Page, "id" | "updatedAt" | "lastEditedBy" | "createdBy">,
  databaseBlockId: string | undefined, enabled: boolean) {
  const database = useDatabaseLastEdit(session, page.id, databaseBlockId, enabled);
  const pageEdit = usePageLastEdit(session, page, enabled && !databaseBlockId);
  const edited = databaseBlockId ? { updatedAt: database?.updatedAt, lastEditedBy: database?.lastEditedBy } : pageEdit;
  const lastEditorId = edited.lastEditedBy || (databaseBlockId ? null : page.createdBy) || null;
  const pageVia = usePageLastEditVia(session, page.id, lastEditorId, enabled && !databaseBlockId);
  return { edited, lastEditorId, via: databaseBlockId ? database?.via ?? { name: "", integration: false } : pageVia };
}
