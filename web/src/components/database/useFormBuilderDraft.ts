import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { GraphView } from "@/contentGraph";
import type { FormConfigureResponse } from "@/formWire.generated";
import { formSaveBase } from "@/lib/formSaveBase";
import { viewWithForm, type FormDraft } from "@/lib/formSaveEntry";
import { absoluteFormUrl } from "@/lib/formViewModel";
import { formRequiresWorkspaceAudience } from "@/lib/formViewProjection";
import { newId } from "@/lib/ids";
import type { NativeFormService } from "@/lib/nativeFormService";
import { pageLeaving } from "@/lib/pageLeaving";
import { useOptionalProductToast } from "@/lib/productToast";
import { publicFormFailureMessage } from "@/lib/publicFormView";
import { ROUTE_CHANGE_EVENT } from "@/lib/router";
import { formRecord, typedField } from "@/lib/typedDraftSender";
import { holdUntilPageGoes } from "@/lib/typedWrites";
import type { DbProperty, FormViewConfig } from "@/lib/types";
import { audienceForView, submitterAccessForView } from "./FormAudienceControls";
import { dropRefusedFormDraft, formBuilderDrawn, formSaveFrom, keepRefusedFormDraft, refusedFormDraft, type RefusedFormDraft } from "@/lib/formDraftsRefused";

/** What became of the builder's changes as last asked for: the server has them, they wait on this device for it, or it refused them. */
type FormSaved = "saved" | "kept" | "refused";

const cloneConfig = (config: FormViewConfig) => structuredClone(config);

/**
 * A form in its builder, and its saving, the one way what is typed goes
 * (typedDraftSender.ts): each change keeps the form whole on this device as
 * it is made, and goes once the changing pauses or ends otherwise, or at once
 * as the builder goes — another page or view opened, the tab hidden, reloaded
 * or closed — into the outbox, which holds it for a server out of reach
 * (formSaveKept.ts). A save goes one at a time: what is changed while one is
 * on its way, or waits for the server, goes after it as one more; only a
 * builder that goes doesn't wait. The page shows the form as it goes, so the
 * page opened again shows it, and one the server refuses shows what the
 * server has again, the builder keeping what was made, to go with the next
 * change or as it goes. Another's changes show as they come while nothing
 * made here waits to be saved, and a save carries the form its changes were
 * made on, so that what another changed meanwhile stays, and shows once it is
 * answered (formSaveBase.ts). One that can't go — refused again, or with a question
 * its audience can't answer — is said as the builder goes, and stays here for
 * it, also when the tab is reloaded or closed (formDraftsRefused.ts).
 */
export function useFormBuilderDraft(input: {
  view: GraphView;
  pageId: string;
  properties: DbProperty[];
  /** The form as the view holds it, or as a new one starts. */
  viewForm: FormViewConfig;
  service: NativeFormService | undefined;
  onConfiguredView: ((view: GraphView) => void) | undefined;
}) {
  const { view, viewForm } = input;
  const { t } = useTranslation("formView");
  const toast = useOptionalProductToast();
  const [before] = useState(() => refusedFormDraft(view.id));
  const [viewDraft] = useState<FormDraft>(() => ({ form: viewForm, audience: audienceForView(view), submitterAccess: submitterAccessForView(view) }));
  const [draft, setDraft] = useState<FormDraft>(before?.draft ?? viewDraft);
  const [dirty, setDirty] = useState(Boolean(before));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState(before?.why ?? "");
  const [link, setLink] = useState({ url: "", token: "" });
  const linkNow = useRef(link);
  // A save's view comes back a render after the save ends (the page's graph
  // reaches its blocks then). Until it does, the view still holds the form the
  // save replaced: the draft keeps what was saved, and a form saved for the
  // first time isn't read as new.
  const [savedOver, setSavedOver] = useState<GraphView["config"] | null>(null);
  const viewBehind = savedOver !== null && view.config.leafenForm === savedOver.leafenForm
    && view.config.leafenFormAudience === savedOver.leafenFormAudience && view.config.leafenFormSubmitterAccess === savedOver.leafenFormSubmitterAccess;
  const [field] = useState(typedField);
  // Set after each drawing: what goes as the builder goes is the form of the view it drew.
  const latest = useRef({ ...input, toast });
  useEffect(() => { latest.current = { ...input, toast }; });
  // The draft as changed in this very task, and its changes counted: the one
  // last made, sent, taken by the server.
  const now = useRef(draft);
  const made = useRef(before ? 1 : 0), sent = useRef(0), taken = useRef(0);
  // The form the draft's changes since were made on: the server's as last shown here, or as sent to it last.
  const read = useRef<FormDraft>(before?.read ?? viewDraft);
  // The saves not yet answered, oldest first; what was changed meanwhile goes after them (`more`).
  const going = useRef<{ kept: boolean; heard: Promise<FormSaved>; base: FormDraft; sent: FormDraft }[]>([]);
  const more = useRef(false);
  const reading = useRef<Promise<unknown> | null>(null);
  const drawn = useRef(true);
  const serverView = useRef(view);
  // Why the server refused the last one it did.
  const refusal = useRef("");
  const untilPageGoes = useRef<(() => void) | null>(null);

  useEffect(() => {
    if (dirty || made.current !== taken.current || viewBehind) return;
    setSavedOver(null);
    now.current = { form: viewForm, audience: audienceForView(view), submitterAccess: submitterAccessForView(view) };
    read.current = now.current;
    setDraft(now.current);
  }, [dirty, view, viewBehind, viewForm]);

  // The view as the server last had it, not as a save on its way shows it: what one refused shows again.
  useEffect(() => {
    if (!going.current.some(({ sent }) => sent.form === view.config.leafenForm)) serverView.current = view;
  }, [view]);

  // Who may answer and what they see after, changed by another while changes
  // made here wait: the form made here is for them, as it will be saved. One
  // asking what they can't answer says so, and one they can answer now goes.
  useEffect(() => {
    if (!dirty || saving || viewBehind || going.current.length) return;
    const theirs = { audience: audienceForView(view), submitterAccess: submitterAccessForView(view) }, mine = now.current, before = read.current;
    const audience = mine.audience === before.audience ? theirs.audience : mine.audience;
    const submitterAccess = mine.submitterAccess === before.submitterAccess ? theirs.submitterAccess : mine.submitterAccess;
    read.current = { ...before, ...theirs };
    if (audience === mine.audience && submitterAccess === mine.submitterAccess) return;
    now.current = { ...mine, audience, submitterAccess };
    setDraft(now.current);
    setError("");
    if (latest.current.service && latest.current.onConfiguredView) keepTyped(answerable(now.current) ? undefined : "");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dirty, saving, view, viewBehind]);

  // A form open to the web asks no one to pick a member or a page of the workspace.
  const answerable = ({ audience, form }: FormDraft, properties = latest.current.properties) => audience !== "web" || !formRequiresWorkspaceAudience(form, properties);
  const compatible = answerable(draft, input.properties);
  // What the draft's changes are measured from: one on its way may be taken or refused yet.
  const baseNow = () => {
    const under = going.current.at(-1);
    return under ? formSaveBase(under.base, under.sent, now.current) : read.current;
  };
  const placeNow = () => ({ pageId: latest.current.pageId, dataSourceId: latest.current.view.dataSourceId, viewId: latest.current.view.id });
  // Made over one on its way, what the form holds by then may be that one's words, the start of these.
  const inputOf = (draft: FormDraft, base: FormDraft) => formSaveFrom(placeNow(), draft, base, going.current.length > 0);

  // Kept to go once the changing pauses, or, refused or not to be sent (`held`, why), for the builder alone.
  function keepTyped(held?: string) {
    const draft = { recordKey: formRecord(latest.current.view.id), kind: "form" as const, hostPageId: latest.current.pageId, formSave: inputOf(now.current, baseNow()) };
    if (held === undefined) field.key(draft, paused);
    else field.record({ ...draft, refused: held });
    untilPageGoes.current ??= holdUntilPageGoes(() => { untilPageGoes.current = null; goNow(); });
  }

  /** Changes the draft, kept on this device now; a form its audience can't answer waits for a change of either. */
  function change(update: (current: FormDraft) => FormDraft) {
    now.current = update(now.current);
    made.current += 1;
    setDraft(now.current);
    setDirty(true);
    setError("");
    if (latest.current.service && latest.current.onConfiguredView) keepTyped(answerable(now.current) ? undefined : "");
  }

  // The changing paused or ended.
  function paused() {
    if (going.current.length && !document.hidden && !pageLeaving()) more.current = true;
    else send();
  }

  // The builder goes: what isn't on its way goes now, refused before or not;
  // what can't go is said and kept once the builder is gone (`left`).
  function goNow(left = false) {
    if (made.current === sent.current) return;
    if (answerable(now.current)) send();
    else if (left) stays(now.current, t("referenceAudienceRequired"), "");
  }

  function stays(draft: FormDraft, why: string, error: string) {
    keepRefusedFormDraft(placeNow(), { draft, read: read.current, why: error });
    latest.current.toast?.notify(t("notSaved", { why }), "error");
  }

  function send(): Promise<FormSaved> | null {
    const { view, pageId, service, onConfiguredView } = latest.current;
    if (!service || !onConfiguredView) return null;
    const sending = now.current, base = baseNow(), turn = made.current, formSave = inputOf(sending, base);
    sent.current = turn;
    more.current = false;
    untilPageGoes.current?.();
    untilPageGoes.current = null;
    setSaving(true);
    setError("");
    let hearKept = () => {};
    const kept = new Promise<FormSaved>((resolve) => { hearKept = () => resolve("kept"); });
    const save = { kept: false, heard: kept, base, sent: sending };
    const onKept = () => { save.kept = true; setSaving(going.current.some((other) => !other.kept)); hearKept(); };
    // On a server of an earlier release a link's read writes the form as it stood (readLink): what is sent goes after it.
    const answer = field.send(async (mutationId = newId()) => {
      if (reading.current && !pageLeaving()) await reading.current;
      return (service.save ?? service.configure)({ mutationId, pageId, ...formSave }, onKept);
    });
    const ended = answer.then((result) => { took(turn, sending, result); return "saved" as const; },
      (cause: unknown) => { refused(turn, sending, cause, save.kept); return "refused" as const; });
    save.heard = Promise.race([kept, ended]);
    going.current.push(save);
    onConfiguredView(viewWithForm(view, sending));
    void ended.then(() => {
      going.current = going.current.filter((other) => other !== save);
      setSaving(going.current.some((other) => !other.kept));
      // What was changed meanwhile and has paused since.
      if (!going.current.length && more.current && made.current !== turn && made.current !== sent.current && answerable(now.current)) send();
    });
    return save.heard;
  }

  function took(turn: number, sending: FormDraft, result: FormConfigureResponse | null) {
    const { view, onConfiguredView } = latest.current;
    taken.current = Math.max(taken.current, turn);
    const has: FormDraft = result ? { form: result.form, audience: result.formLink.audience, submitterAccess: result.formLink.submitterAccess } : sending;
    if (result) noteLink(result);
    read.current = sending;
    serverView.current = viewWithForm(view, has);
    // One newer on its way shows already.
    if (sent.current !== turn) return;
    onConfiguredView?.(serverView.current);
    // A change made while this saved stays, and saves next.
    if (made.current !== turn) return;
    setSavedOver(view.config);
    now.current = { ...has, form: cloneConfig(has.form) };
    read.current = now.current;
    setDraft(now.current);
    setDirty(false);
  }

  function refused(turn: number, sending: FormDraft, cause: unknown, wasKept: boolean) {
    const { onConfiguredView } = latest.current;
    const why = publicFormFailureMessage(cause, "configuration.write");
    refusal.current = t("notSaved", { why });
    // One kept and refused since is said with why where the outbox's refusals are, the page read again.
    if (!drawn.current) {
      if (!wasKept && made.current === turn) stays(sending, why, why);
      return;
    }
    setError(why);
    if (sent.current !== turn) return;
    if (!wasKept) onConfiguredView?.(serverView.current);
    sent.current = taken.current;
    // Kept on this device still, to go with the next change or as the builder goes.
    if (made.current === turn) keepTyped(why);
  }

  // A form refused, or left unsent by a tab gone, as this builder stood clean: its changes are this builder's, to go with the next.
  function takeHeld({ draft, read: base, why }: RefusedFormDraft) {
    if (made.current !== taken.current || going.current.length) return false;
    if (base) read.current = base;
    now.current = draft;
    made.current += 1;
    setDraft(draft);
    setDirty(true);
    setError(why);
    keepTyped(why);
    return true;
  }

  function noteLink({ formLink }: FormConfigureResponse) {
    linkNow.current = formLink.enabled ? { url: absoluteFormUrl(formLink.token), token: formLink.token } : { url: "", token: "" };
    setLink(linkNow.current);
  }

  /** Settles once what is on the screen is saved, what is on its way waited for: "" then, else why it isn't. */
  async function settled(): Promise<string> {
    if (!answerable(now.current)) return t("referenceAudienceRequired");
    for (;;) {
      const under = going.current.at(-1)?.heard ?? (made.current === taken.current ? null : send());
      if (!under) return made.current === taken.current ? "" : t("setupPending");
      const outcome = await under;
      if (outcome === "kept") return t("waitsToSave");
      if (outcome === "refused" && made.current !== taken.current) return refusal.current;
    }
  }

  /**
   * The form's link; not known yet, it is asked for by saving the form as it
   * stands, which writes nothing on its page (form_save_unchanged.go). "" for
   * one nobody may answer; throws when it can't be had.
   */
  async function readLink(): Promise<string> {
    const { service, pageId } = latest.current;
    if (linkNow.current.url || !service || now.current.audience === "none") return linkNow.current.url;
    const asked = service.configure({ mutationId: newId(), pageId, ...inputOf(now.current, now.current) });
    reading.current = asked.catch(() => undefined).finally(() => { reading.current = null; });
    const result = await asked;
    noteLink(result);
    return linkNow.current.url;
  }

  // The builder goes as another page or view opens: heard from the address
  // before the page it was on is let go of, so that page shows the form when
  // it opens again, and as it leaves the screen otherwise.
  const goNowRef = useRef(goNow), takeHeldRef = useRef(takeHeld);
  useEffect(() => { goNowRef.current = goNow; takeHeldRef.current = takeHeld; });
  useEffect(() => {
    drawn.current = true;
    const { id } = latest.current.view, gone = formBuilderDrawn(id, { take: (held) => takeHeldRef.current(held), holds: () => made.current !== taken.current });
    // What was refused as it went before is this builder's again, kept on this device as any change.
    if (before && refusedFormDraft(id) === before) keepTyped(before.why);
    dropRefusedFormDraft(id);
    const leave = () => goNowRef.current();
    window.addEventListener(ROUTE_CHANGE_EVENT, leave, true);
    window.addEventListener("popstate", leave, true);
    return () => {
      window.removeEventListener(ROUTE_CHANGE_EVENT, leave, true);
      window.removeEventListener("popstate", leave, true);
      drawn.current = false;
      gone();
      goNowRef.current(true);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return { draft, change, compatible, dirty, saving, error, link, viewBehind, settled, readLink };
}
