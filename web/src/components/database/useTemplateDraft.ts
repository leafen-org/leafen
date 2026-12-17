import { useCallback, useEffect, useRef, useState } from "react";
import type { DatabaseToolbarTemplateMetadataWire } from "@/databaseToolbarConfigWire.generated";
import { keepTemplateDraft, keptTemplateParts, sendKeptTemplateDrafts, sendTemplateDraftNow } from "@/lib/templateDraftSend";
import { templateHoldsPart, templatePartOf, templatePartsChanged, withTemplateParts } from "@/lib/templateParts";
import type { Session } from "@/types";

type Template = DatabaseToolbarTemplateMetadataWire;

/**
 * A template as its page shows its title: one with a name and no title (made with a name alone, or a copy of one,
 * "Rpt" → "Rpt (1)") has its name as its title's text, a template having one name, what is typed going on
 * after it.
 */
function titledTemplate(template: Template): Template {
  return template.title.trim() || !template.name.trim() ? template : { ...template, title: template.name };
}

/**
 * What a template's editor holds: the template, with what its person writes
 * in it, kept on the device as it is written and sent behind as any edit is
 * (templateDraftSend.ts) — the parts they changed, each on its own, so what
 * someone else or another tab changed of it meanwhile stays, and shows here
 * as the template is read again. Left any way — closed, another address, the
 * tab hidden or gone — what was written goes at once.
 */
export function useTemplateDraft({ session, template, editable, pageId, dataSourceId, onRefused }: {
  session: Session | null;
  template: Template;
  editable: boolean;
  /** The page holding the database, and its data source, whose settings keep the template. */
  pageId: string;
  dataSourceId: string;
  /** Hears a change the server won't take. */
  onRefused(): void;
}) {
  const [draft, setDraft] = useState(() => titledTemplate(template));
  // The template as it was kept last, which says what its person changes from there, and as it was read last.
  const keptFor = useRef(draft), readAt = useRef(draft), draftNow = useRef(draft);
  draftNow.current = draft;
  // The parts its person hasn't changed since it was `before`, as they are now, taken as read: none is their change.
  const take = (before: Template, parts: ReturnType<typeof templatePartsChanged>) => {
    const taken = parts.filter(({ part }) => templateHoldsPart(draftNow.current, templatePartOf(before, part)));
    if (!taken.length) return;
    keptFor.current = withTemplateParts(keptFor.current, taken);
    setDraft((current) => current.id === before.id ? withTemplateParts(current, taken) : current);
  };
  // The draft follows another template; a change kept here and not yet sent —
  // left by a reload, or while the server was out of reach — shows in it.
  useEffect(() => {
    const opened = titledTemplate(template);
    setDraft(opened);
    keptFor.current = readAt.current = draftNow.current = opened;
    if (!session) return;
    let live = true;
    void keptTemplateParts(session, template.id).then((kept) => {
      if (!live || !kept.length) return;
      take(opened, kept);
      sendKeptTemplateDrafts(session);
    });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- another template's alone
  }, [template.id]);
  const keep = useRef((_held: Template) => {});
  keep.current = (held) => {
    if (!session || !editable || keptFor.current.id !== held.id) return;
    const parts = templatePartsChanged(keptFor.current, held);
    if (!parts.length) return;
    keptFor.current = held;
    keepTemplateDraft(session, { templateId: held.id, pageId, dataSourceId, parts, template, onRefused });
  };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => keep.current(draft), [draft.id, draft.icon, draft.name, draft.title, draft.properties, draft.propertySpans]);
  // Read again at a later revision, it gives the parts changed elsewhere —
  // after this turn's own writing is kept, and leaving what is being written
  // as it is. A change the server refused takes back nothing written here.
  useEffect(() => {
    const before = readAt.current, read = titledTemplate(template);
    if (before.id !== read.id || read.templateAuthorityRevision <= before.templateAuthorityRevision) return;
    readAt.current = read;
    take(before, templatePartsChanged(before, read));
  }, [template]);
  useEffect(() => {
    if (!session) return;
    const now = () => sendTemplateDraftNow(session, template.id);
    const hidden = () => { if (document.visibilityState === "hidden") now(); };
    window.addEventListener("pagehide", now);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      window.removeEventListener("pagehide", now);
      document.removeEventListener("visibilitychange", hidden);
      now();
    };
  }, [session, template.id]);
  /** Makes a change and keeps it at once, for one whose editor may be gone before it draws. */
  const keepNow = useCallback((change: (current: Template) => Template) => {
    draftNow.current = change(draftNow.current);
    keep.current(draftNow.current);
    setDraft(change);
  }, []);
  return { draft, setDraft, draftNow, keepNow };
}
