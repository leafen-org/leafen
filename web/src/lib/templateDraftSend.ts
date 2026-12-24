import { useSyncExternalStore } from "react";
import { LeafenApiError } from "@/apiTransport";
import { mutateDatabaseToolbarConfig, readDatabaseToolbarConfig } from "@/databaseToolbarConfigApi";
import {
  databaseToolbarConfigErrorCodes,
  type DatabaseToolbarConfigMetadataResponse,
  type DatabaseToolbarTemplateMetadataWire,
} from "@/databaseToolbarConfigWire.generated";
import type { Session } from "@/types";
import { newId } from "./ids";
import { createRetryPacing } from "./retryPacing";
import { onServerAnswersAgain } from "./serverAnswers";
import { isServerUnreachable } from "./serverReach";
import {
  nextKeptAt, persistTemplateDrafts, readKeptTemplateDrafts, templateDraftKey, templateDraftPartKey, templateDraftsAnswered,
  templateDraftsHere as drafts, templateDraftsNow, type TemplateDraft,
} from "./templateDraftsKept";
import { templateHoldsPart, templatePartsWrite, withTemplateParts, type TemplateHolding, type TemplatePart, type TemplatePartNow } from "./templateParts";
import { templateMade } from "./templatesMadeHere";

/**
 * What a database template's editor writes — its title, values and icon —
 * is kept on this device as it is written and goes to the server behind,
 * as any other edit does (a press answers on the
 * next frame): kept only in the editor until it closed, a title typed and
 * values chosen went when the editor was left open through a reload or
 * another address (2026-11-14). A change the server hasn't answered is kept
 * here through a reload, a closed tab or a server out of reach, and sent
 * once it answers again (sendKeptTemplateDrafts); the menus show it
 * meanwhile (useTemplateDraftsShown). A change is of the parts its person
 * changed alone (templateParts.ts): what someone else, or another tab,
 * changed of the template meanwhile stays, and of one part the later stays.
 * Changes go one after another for a template, those waiting together, by
 * the revision the server last gave; refused for one it moved past, the
 * template is read again and they are sent over it, a few times at once and
 * then after a pause, for as long as others go on changing it: what a person
 * typed is never let go for that. What is kept, and how many, is
 * templateDraftsKept.ts's.
 */

/** A template's parts shown over the settings as read: each until it is sent, or until they hold the `revision` it went with. */
export type TemplateDraftShown = { templateId: string; parts: readonly (TemplatePartNow & { revision?: number })[] };

const SEND_AFTER_MS = 400;
const NO_DRAFTS: readonly TemplateDraftShown[] = [];

// Sent, shown until the settings are read again past them.
const sent = new Map<string, { templateId: string; dataSourceId: string; parts: Map<TemplatePart, TemplatePartNow & { revision: number }> }>();
// Each template as it is held at the revision its last answer or read gave, so the next change needs no read first.
type KnownTemplate = { revision: number; holding: TemplateHolding };
const known = new Map<string, KnownTemplate>();
const turns = new Map<string, Promise<void>>();
const timers = new Map<string, number>();
const refused = new Map<string, (error: unknown) => void>();
const listeners = new Set<() => void>();
const sentListeners = new Set<(dataSourceId: string) => void>();
let latest: Session | null = null;

const shownCache = new Map<string, readonly TemplateDraftShown[]>();

function changed() {
  shownCache.clear();
  for (const listener of [...listeners]) listener();
}

const holdingOf = ({ icon, name, title, properties, propertySpans }: TemplateHolding): TemplateHolding => ({ icon, name, title, properties, propertySpans });

// The changes held here for the template, or the person, the key begins with.
const under = (key: string) => [...drafts].flatMap(([partKey, draft]) => partKey.startsWith(`${key}\u0000`) ? [draft] : []);

const readKept = (session: Session): Promise<TemplateDraft[]> => readKeptTemplateDrafts(session.user.id).catch(() => []);

// The changes another tab may have a later one of, or have had answered: read
// from the device, waiting for the server, or met by another change there.
// One just written in this tab is the latest.
const maybeBehind = new Set<string>();

async function templateNow(session: Session, draft: TemplateDraft) {
  let config: DatabaseToolbarConfigMetadataResponse = await readDatabaseToolbarConfig(session, draft.pageId, draft.dataSourceId);
  let template = config.templates.find(({ id }) => id === draft.templateId);
  for (let pages = 0; !template && config.hasMore && config.nextCursor && pages < 20; pages += 1) {
    config = await readDatabaseToolbarConfig(session, draft.pageId, draft.dataSourceId, { cursor: config.nextCursor });
    template = config.templates.find(({ id }) => id === draft.templateId);
  }
  return template;
}

const gone = (error: unknown) => error instanceof LeafenApiError && (error.status === 403 || error.status === 404
  || error.code === databaseToolbarConfigErrorCodes.notFound);
const conflict = (error: unknown) => error instanceof LeafenApiError && error.code === databaseToolbarConfigErrorCodes.conflict;

// The template's changes to send now: a later one another tab kept in its
// place, none once the server answered it or a later one there.
async function changesNow(session: Session, key: string): Promise<TemplateDraft[]> {
  const userId = session.user.id;
  for (;;) {
    const held = under(key), asked = held.filter((draft) => maybeBehind.has(templateDraftPartKey(userId, draft)));
    if (!asked.length) return held;
    const now = new Map((await templateDraftsNow(userId, asked)).map((draft) => [draft.part, draft]));
    let moved = false, written = false;
    for (const draft of asked) {
      const partKey = templateDraftPartKey(userId, draft), next = now.get(draft.part);
      // Written again here meanwhile: asked of again.
      if (drafts.get(partKey) !== draft) written = true;
      else if (next !== draft) {
        moved = true;
        if (next) drafts.set(partKey, next);
        else drafts.delete(partKey);
      }
    }
    if (moved) changed();
    if (!written) return under(key);
  }
}

// Sends the template's changes as they are now, again while newer ones came meanwhile.
async function sendTurn(session: Session, key: string) {
  const userId = session.user.id;
  for (;;) {
    const held = under(key);
    if (!held.length) return;
    await templateMade(held[0].templateId);
    const { templateId, dataSourceId } = held[0];
    let going = held;
    let at = known.get(key);
    let done = false;
    for (let tries = 3; tries > 0 && !done; tries -= 1) {
      const now = await changesNow(session, key);
      if (!now.length) {
        // Answered in another tab: what is shown here is read again.
        for (const listener of [...sentListeners]) listener(dataSourceId);
        return;
      }
      going = now;
      try {
        if (!at) {
          const template = await templateNow(session, going[0]);
          // Gone, or in the trash: nothing to write it to.
          if (!template || template.deleted) {
            templateDraftsAnswered(userId, going);
            changed();
            return;
          }
          at = { revision: template.templateAuthorityRevision, holding: holdingOf(template) };
          known.set(key, at);
          if (going.every((draft) => templateHoldsPart(template, draft))) {
            done = true;
            break;
          }
        }
        const answer = await mutateDatabaseToolbarConfig(session, going[0].pageId, dataSourceId, {
          requestId: newId(), expectedWorkspaceContentRevision: 0,
          operations: [{ kind: "updateTemplate", templateId, expectedRevision: at.revision, ...templatePartsWrite(at.holding, going) }],
        });
        const revision = answer.templateAuthorityRevision;
        known.set(key, { revision, holding: withTemplateParts(at.holding, going) });
        const parts = new Map(sent.get(key)?.parts);
        for (const { part, value, spans } of going) parts.set(part, { part, value, spans, revision });
        sent.set(key, { templateId, dataSourceId, parts });
        done = true;
      } catch (error) {
        known.delete(key);
        at = undefined;
        for (const draft of going) maybeBehind.add(templateDraftPartKey(userId, draft));
        if (conflict(error)) {
          if (tries > 1) continue;
          // Changed by others each time it went: it waits here, and goes again over what the template holds by then.
          pacing.waited();
          sendAfterPause();
          return;
        }
        // Out of reach, it waits here to go once the server answers.
        if (isServerUnreachable(error)) {
          pacing.waited();
          return;
        }
        templateDraftsAnswered(userId, going);
        changed();
        if (!gone(error)) refused.get(key)?.(error);
        return;
      }
    }
    pacing.answered();
    templateDraftsAnswered(userId, going);
    changed();
    for (const listener of [...sentListeners]) listener(dataSourceId);
  }
}

function send(session: Session, key: string) {
  const timer = timers.get(key);
  if (timer !== undefined) window.clearTimeout(timer);
  timers.delete(key);
  const running = turns.get(key);
  const turn = (running ?? Promise.resolve()).then(() => sendTurn(session, key)).catch(() => undefined).finally(() => {
    if (turns.get(key) === turn) turns.delete(key);
  });
  turns.set(key, turn);
  return turn;
}

// Sent again as the server answers again, no sooner than the pause after a
// send that found it out of reach (retryPacing.ts).
const pacing = createRetryPacing();
const sendAfterPause = () => pacing.request(() => { if (latest) sendKeptTemplateDrafts(latest); });
let hearing = false;
function hearServerAgain() {
  if (hearing) return;
  hearing = true;
  onServerAnswersAgain(sendAfterPause);
}

/**
 * Keeps the parts of a template its editor changed, sent shortly after the
 * last keystroke; `template` is it as the editor read it, and `onRefused`
 * hears a change the server won't take. A template made here and not yet
 * made by the server holds no revision (0, its revisions start at 1): it is
 * read once it is made (templatesMadeHere.ts), as one never read.
 */
export function keepTemplateDraft(session: Session, input: {
  templateId: string; pageId: string; dataSourceId: string; parts: readonly TemplatePartNow[];
  template?: TemplateHolding & { templateAuthorityRevision: number };
  onRefused?(error: unknown): void;
}) {
  latest = session;
  hearServerAgain();
  const { templateId, pageId, dataSourceId, template } = input, key = templateDraftKey(session.user.id, templateId);
  for (const { part, value, spans } of input.parts) {
    const draft: TemplateDraft = { templateId, pageId, dataSourceId, part, value, ...(spans?.length ? { spans } : {}), keptAt: nextKeptAt() };
    const partKey = templateDraftPartKey(session.user.id, draft);
    drafts.set(partKey, draft);
    maybeBehind.delete(partKey);
  }
  if (template && template.templateAuthorityRevision > (known.get(key)?.revision ?? 0) && !turns.has(key)) {
    known.set(key, { revision: template.templateAuthorityRevision, holding: holdingOf(template) });
  }
  if (input.onRefused) refused.set(key, input.onRefused);
  changed();
  persistTemplateDrafts(session.user.id);
  const timer = timers.get(key);
  if (timer !== undefined) window.clearTimeout(timer);
  timers.set(key, window.setTimeout(() => void send(session, key), SEND_AFTER_MS));
}

/** Sends the template's kept change now, as its editor closes. */
export function sendTemplateDraftNow(session: Session, templateId: string) {
  const key = templateDraftKey(session.user.id, templateId);
  refused.delete(key);
  if (timers.has(key)) void send(session, key);
}

/** The template's changed parts kept here, from an earlier tab too. */
export async function keptTemplateParts(session: Session, templateId: string): Promise<TemplatePartNow[]> {
  const here = under(templateDraftKey(session.user.id, templateId)), kept = new Map<TemplatePart, TemplateDraft>();
  for (const draft of (await readKept(session)).filter((entry) => entry.templateId === templateId)) kept.set(draft.part, draft);
  for (const draft of await templateDraftsNow(session.user.id, here)) if (draft.keptAt >= (kept.get(draft.part)?.keptAt ?? 0)) kept.set(draft.part, draft);
  return [...kept.values()];
}

/**
 * Sends the template changes kept here the server may lack: those a tab
 * reloaded or closed left, and those kept while it was out of reach.
 */
export function sendKeptTemplateDrafts(session: Session) {
  latest = session;
  hearServerAgain();
  void readKept(session).then((kept) => {
    for (const draft of kept) {
      const partKey = templateDraftPartKey(session.user.id, draft);
      if ((drafts.get(partKey)?.keptAt ?? 0) >= draft.keptAt) continue;
      drafts.set(partKey, draft);
      maybeBehind.add(partKey);
    }
    if (kept.length) changed();
    for (const key of new Set(under(session.user.id).map(({ templateId }) => templateDraftKey(session.user.id, templateId)))) {
      if (!turns.has(key) && !timers.has(key)) void send(session, key);
    }
  });
}

/** Hears a template's change of the data source answered by the server, so its settings are read again. */
export function onTemplateDraftSent(dataSourceId: string, listener: () => void) {
  const heard = (id: string) => { if (id === dataSourceId) listener(); };
  sentListeners.add(heard);
  return () => { sentListeners.delete(heard); };
}

/** The data source's template changes to show over its settings as read. */
export function useTemplateDraftsShown(session: Session | null, dataSourceId: string): readonly TemplateDraftShown[] {
  return useSyncExternalStore((listener) => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, () => {
    if (!session) return NO_DRAFTS;
    const cacheKey = `${session.user.id}\u0000${dataSourceId}`;
    const cached = shownCache.get(cacheKey);
    if (cached) return cached;
    const prefix = `${session.user.id}\u0000`;
    const shown = new Map<string, Map<TemplatePart, TemplatePartNow & { revision?: number }>>();
    for (const [key, { dataSourceId: source, templateId, parts }] of sent) {
      if (key.startsWith(prefix) && source === dataSourceId) shown.set(templateId, new Map(parts));
    }
    for (const { part, value, spans, ...draft } of under(session.user.id)) {
      if (draft.dataSourceId !== dataSourceId) continue;
      const parts = shown.get(draft.templateId) ?? new Map<TemplatePart, TemplatePartNow>();
      shown.set(draft.templateId, parts.set(part, { part, value, spans }));
    }
    const value = shown.size ? [...shown].map(([templateId, parts]) => ({ templateId, parts: [...parts.values()] })) : NO_DRAFTS;
    shownCache.set(cacheKey, value);
    return value;
  });
}

/** The templates as read with the changed parts shown over them; a sent one only until they hold its revision. */
export function withTemplateDrafts<Template extends DatabaseToolbarTemplateMetadataWire>(
  templates: readonly Template[], shown: readonly TemplateDraftShown[],
): Template[] {
  if (!shown.length) return templates as Template[];
  const byId = new Map(shown.map((entry) => [entry.templateId, entry]));
  return templates.map((template) => {
    const entry = byId.get(template.id);
    return entry ? withTemplateParts(template, entry.parts.filter(({ revision }) => (
      revision === undefined || template.templateAuthorityRevision < revision))) : template;
  });
}
