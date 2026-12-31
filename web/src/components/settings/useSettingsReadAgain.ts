import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { spotControls } from "@/lib/focusThroughWaits";
import { isTextField } from "@/lib/menuKeyboard";
import { layerOpenOver, onLayersChanged } from "@/lib/overlayLayer";
import { useOptionalProductToast } from "@/lib/productToast";
import { afterOwnWrites, ownWritesInFlight } from "@/lib/ownWritesInFlight";
import { onServerAnswersAgain } from "@/lib/serverAnswers";
import { onServerSettingsChangedElsewhere, ownServerSettingsChangeJustMade } from "@/lib/serverSettingsEvents";
import { onSettingsNoAnswer, type SettingsNoAnswer } from "@/lib/settingsErrors";
import { keepShownOnce, leaveShownOnce } from "@/lib/shownOnce";
import { onUncertainWritesSettled } from "@/lib/uncertainWrites";
import { fieldHoldsWords, settingsChangesUnsaved } from "./settingsUnsaved";
import type { WorkspaceSettingsAccess } from "./WorkspaceSettingsPage";

// The server's sections that read what they show themselves, drawn again
// when the server's settings changed elsewhere (lib/serverSettingsEvents.ts)
// while nothing is being written in them: a field in use or holding what
// someone wrote (a search, a new account's form) keeps the section as it is
// until it is left, saved or gone. One showing what the server keeps says so (asSaved) and holds
// nothing up (2026-12-30: the day's number of mails, always there, kept an app
// installed elsewhere from ever showing). Remote access and the accounts
// follow in place, and the sections the window's server settings draw take
// them as they are read again (useAdministratorAccess.ts).
const SERVER_SECTIONS_READ_AGAIN = new Set(["server-data", "server-standby", "server-restore", "server-apps", "server-audit"]);
// How long what a press answered stays in its section, as long as a notice does,
// and how often a section with something written in it is looked at again.
const ANSWER_READ_MS = 5_000;

/**
 * The settings window's section read again once the server answers after a
 * request it didn't answer, or once the server's settings an administrator
 * has open changed elsewhere, and what the window says meanwhile; returns
 * the count the section is drawn anew on.
 */
export function useSettingsReadAgain(
  panelRef: RefObject<HTMLDivElement | null>,
  workspaceAccess: WorkspaceSettingsAccess | null,
  workspaceRefresh: () => Promise<void>,
  section: string,
) {
  // A change sent without the server's answer may have been taken after all:
  // once the server answers again, the section reads what it holds. Only the
  // section is drawn again, and the person stays where they were in it — at
  // its scroll, on the control they had — while it reads (2026-11-05: the
  // whole window was drawn anew, the cursor went to the search and the
  // section to its top).
  const [readAgain, setReadAgain] = useState(0);
  const heldPlace = useRef<SettingsPlace | null>(null);
  const accessRef = useRef(workspaceAccess);
  accessRef.current = workspaceAccess;
  const workspaceRefreshRef = useRef(workspaceRefresh);
  workspaceRefreshRef.current = workspaceRefresh;
  const toast = useOptionalProductToast();
  const toastRef = useRef(toast);
  toastRef.current = toast;
  const sectionRef = useRef(section);
  sectionRef.current = section;
  // Changes the person hasn't saved are not read over: a form with its own
  // save keeps them, and a field being typed in is read again once left. A
  // window, menu or picker opened from the section stays too, and the section
  // reads once it closes (2026-11-06: the export window went with the
  // section as the server came back, its export left to finish unseen).
  useEffect(() => {
    let waiting: (() => void) | undefined;
    // Whether what the window reads for its sections is read again first:
    // after a request the server didn't answer, not for a server setting
    // changed elsewhere, which the section reads itself.
    let withWindow = false;
    // Whether the read is only for a server setting changed elsewhere, which
    // what was written in the section meanwhile holds up.
    let serverOnly = false;
    // Whether such a change isn't shown yet: whatever else the section was to
    // be read for, one held up by what is written shows it afterwards.
    let owed = false;
    const heldByWords = () => { if (owed) readServerSectionLater(); };
    const waitForLayers = () => {
      waiting?.();
      let frame = 0;
      const stopListening = onLayersChanged(() => {
        const now = panelRef.current;
        if (frame || (now && layerOpenOver(now))) return;
        // What closed hands the focus back first, as late as its next frame,
        // so the section drawn again keeps it on the control it went to.
        frame = window.requestAnimationFrame(() => { frame = window.requestAnimationFrame(readOn); });
      });
      waiting = () => { stopListening(); window.cancelAnimationFrame(frame); };
    };
    const read = () => {
      waiting?.();
      waiting = undefined;
      const panel = panelRef.current;
      if (settingsChangesUnsaved()) { heldByWords(); return; }
      if (panel && layerOpenOver(panel)) { waitForLayers(); return; }
      const active = document.activeElement;
      if (panel && active instanceof HTMLElement && panel.contains(active) && (isTextField(active) || active.isContentEditable)) {
        const left = () => readOn();
        active.addEventListener("focusout", left, { once: true });
        waiting = () => active.removeEventListener("focusout", left);
        return;
      }
      const whole = withWindow;
      const draw = () => {
        // What was pressed as a menu or a question closed lands first, and says
        // how it went where it was pressed: drawn anew under it, the section
        // dropped the answer. It stays to be read before the section is drawn
        // with what changed elsewhere, which it still lacks. A server near by
        // may have answered already.
        if (ownWritesInFlight() || (!whole && ownServerSettingsChangeJustMade())) {
          let left = false;
          waiting = () => { left = true; };
          void afterOwnWrites().then(() => {
            if (left) return;
            waiting = undefined;
            if (whole) draw();
            else readServerSectionLater();
          });
          return;
        }
        // Not over typing begun meanwhile.
        const now = panelRef.current;
        const typing = document.activeElement instanceof HTMLElement && now?.contains(document.activeElement)
          && (isTextField(document.activeElement) || document.activeElement.isContentEditable);
        if (!now) return;
        if (typing || settingsChangesUnsaved()) { heldByWords(); return; }
        if (layerOpenOver(now)) { waitForLayers(); return; }
        owed = false;
        heldPlace.current = placeIn(now);
        keepShownOnce();
        setReadAgain((count) => count + 1);
      };
      if (!withWindow) { draw(); return; }
      withWindow = false;
      // What the window reads for its sections (an organization's policies)
      // is read again with them: the sections start from it (2026-11-06: a
      // switch's change landed as the network came back, and the section
      // drawn again showed the value read before).
      accessRef.current?.enterprise.refresh();
      accessRef.current?.organizationSettings.refresh();
      // The workspace the sections start from (its name, its icon) comes in
      // first; a section drawn before it would show the name read before.
      void workspaceRefreshRef.current().catch(() => undefined).finally(draw);
    };
    // A read that waited goes on as it was asked for.
    const readOn = () => {
      waiting?.();
      waiting = undefined;
      if (serverOnly) readServerSection();
      else read();
    };
    const readServerSection = () => {
      if (!SERVER_SECTIONS_READ_AGAIN.has(sectionRef.current)) return;
      owed = true;
      if (!waiting) serverOnly = true;
      const panel = panelRef.current;
      const written = panel && [...panel.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>("input, textarea")]
        .some((field) => isTextField(field) && field.type !== "hidden" && (field === document.activeElement || fieldHoldsWords(field)));
      // The change is shown once what was written is saved or gone; a wait
      // already there ends in a read, which shows it too.
      if (!written && !settingsChangesUnsaved()) read();
      else if (!waiting) readServerSectionLater();
    };
    const readServerSectionLater = () => {
      const timer = window.setTimeout(() => { waiting = undefined; readServerSection(); }, ANSWER_READ_MS);
      waiting = () => window.clearTimeout(timer);
    };
    // A change the server didn't answer is said once, here, in a notice that
    // pushes no row and stays until the server answers and the section is
    // read again; a read's is said in its section, read again as the server
    // answers (settingsNoAnswerText).
    let said: SettingsNoAnswer | null = null;
    const unsay = () => {
      if (said?.write) toastRef.current?.dismissMessage(said.text);
      said = null;
    };
    const stopSaying = onSettingsNoAnswer((next) => {
      if (said?.text === next.text || (said?.write && !next.write)) return;
      said = next;
      if (next.write) toastRef.current?.notify(next.text, "default", undefined, undefined, undefined, undefined, true);
    });
    const stopSettled = onUncertainWritesSettled(() => { unsay(); withWindow = true; serverOnly = false; read(); });
    const stopAnswers = onServerAnswersAgain(() => {
      if (!said || said.write) return;
      said = null;
      withWindow = true;
      serverOnly = false;
      read();
    });
    // A change this tab made itself, which its section shows already, isn't
    // drawn over: its own request lands first (lib/serverSettingsEvents.ts).
    const stopServer = onServerSettingsChangedElsewhere(readServerSection);
    return () => { stopSaying(); stopSettled(); stopAnswers(); stopServer(); unsay(); waiting?.(); };
  }, []);
  useLayoutEffect(() => {
    const place = heldPlace.current;
    heldPlace.current = null;
    return place && panelRef.current ? keepPlace(panelRef.current, place) : undefined;
  }, [readAgain]);
  // What the section drew once stays as it is drawn again, and goes with the section.
  useEffect(() => leaveShownOnce, [section]);
  return readAgain;
}

/** Where the focus was: the control itself, and the first control of the row
 * it sat in, each as what the control is rather than its place in the order. */
type FocusSpot = { key: string; nth: number };
type SettingsPlace = { scroll: number; focus: FocusSpot | null; row: FocusSpot | null; tabs: string[]; folds: FocusSpot[] };

// What a control is, not how it stands: neither that it has the focus, by a
// key or by the mouse, nor whether it is on — turned elsewhere, a switch is
// still the one they were on (2026-12-30: the focus went on to the section's
// first switch, which Space would have turned).
const FOCUS_MARKS = new Set(["data-focus-visible", "data-pointer-focus"]);
// Nor what its drawing put in its id (useId, which writes "_r_1a_", alone or
// among a list's and a tab's own words): drawn again, the same control has another.
const GIVEN_ID = /_r_[0-9a-z]+_/gu;

function controlKey(control: HTMLElement) {
  const data = [...control.attributes].filter(({ name }) => name.startsWith("data-") && !FOCUS_MARKS.has(name))
    .map(({ name, value }) => (value === "true" || value === "false" ? name : `${name}=${value}`)).join(",");
  const label = control.getAttribute("aria-label") ?? "";
  // A list's own words are what is chosen in it, which may be what changed: its label names it.
  const words = control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement || control instanceof HTMLSelectElement
    ? control.getAttribute("type") ?? "" : label ? "" : (control.textContent ?? "").trim().slice(0, 60);
  return [control.tagName, control.id.replace(GIVEN_ID, ""), control.getAttribute("name") ?? "", label, data, words].join("|");
}

function spotIn(controls: HTMLElement[], control: HTMLElement, keyOf = controlKey): FocusSpot {
  const key = keyOf(control);
  return { key, nth: controls.filter((candidate) => keyOf(candidate) === key).indexOf(control) };
}

function findSpot(controls: HTMLElement[], spot: FocusSpot | null, keyOf = controlKey) {
  return spot ? controls.filter((candidate) => keyOf(candidate) === spot.key)[Math.max(0, spot.nth)] : undefined;
}

/** The first control of the row a control sits in: the nearest box around it
 * holding more than one control (a name field and its "저장하기", say). */
function rowFirst(panel: HTMLElement, control: HTMLElement) {
  for (let box = control.parentElement; box && box !== panel; box = box.parentElement) {
    const inside = spotControls(box);
    if (inside.length > 1) return inside[0];
  }
  return null;
}

function placeIn(panel: HTMLElement): SettingsPlace {
  const active = document.activeElement;
  const controls = spotControls(panel);
  const mine = active instanceof HTMLElement && panel.contains(active) && controls.includes(active) ? active : null;
  const first = mine ? rowFirst(panel, mine) : null;
  const focus = mine ? spotIn(controls, mine) : null;
  const row = first ? spotIn(controls, first) : null;
  // The tab a section was on (사람's 그룹, say) is part of where the person
  // was (2026-11-06: drawn again, it went back to 멤버).
  const tabs = [...panel.querySelectorAll<HTMLElement>('[role="tab"][aria-selected="true"]')].map((tab) => tab.textContent ?? "");
  // So is a fold they opened (the agents' "문구 보기와 다른 방법", say):
  // drawn again, it came back folded and what they read went from under them
  // (2026-12-02, as the server answered again after a list read it missed).
  const folds = panelFolds(panel);
  const open = folds.filter((fold) => fold.open).map((fold) => spotIn(folds, fold, foldKey));
  return { scroll: panel.scrollTop, focus, row, tabs, folds: open };
}

/** The section's folds, each known by its marks and its summary's words. */
function panelFolds(panel: HTMLElement) {
  return [...panel.querySelectorAll<HTMLDetailsElement>("details")];
}

function foldKey(fold: HTMLElement) {
  const data = [...fold.attributes].filter(({ name }) => name.startsWith("data-")).map(({ name, value }) => `${name}=${value}`).join(",");
  return `${data}|${(fold.querySelector(":scope > summary")?.textContent ?? "").trim()}`;
}

/** Keeps the scroll and the focused control a section had while it is drawn
 * again and reads, until it settles or the person scrolls, presses or types. */
function keepPlace(panel: HTMLElement, place: SettingsPlace) {
  // The window's own focus keeper hands a focus whose control went to the
  // next one there, and on to "닫기": until the person acts,
  // the control they had takes it back wherever in the window it went.
  const window_ = panel.closest<HTMLElement>("[role=dialog]") ?? panel;
  const tabsLeft = [...place.tabs];
  const foldsLeft = [...place.folds];
  const keep = () => {
    for (const label of [...tabsLeft]) {
      const tab = [...panel.querySelectorAll<HTMLElement>('[role="tab"]')].find((candidate) => candidate.textContent === label);
      if (!tab) continue;
      tabsLeft.splice(tabsLeft.indexOf(label), 1);
      if (tab.getAttribute("aria-selected") !== "true") tab.click();
    }
    // A fold opens again as its section draws it, before the scroll it holds is kept.
    for (const spot of [...foldsLeft]) {
      const fold = findSpot(panelFolds(panel), spot, foldKey);
      if (!(fold instanceof HTMLDetailsElement)) continue;
      foldsLeft.splice(foldsLeft.indexOf(spot), 1);
      fold.open = true;
    }
    if (panel.scrollHeight - panel.clientHeight >= place.scroll) panel.scrollTop = place.scroll;
    if (!place.focus) return;
    const active = document.activeElement;
    const nowhere = !active || active === document.body || active === document.documentElement;
    // The same control, or where it went (a "저장하기" shown only while the
    // name is unsaved) its row's first, never the control at its old place in
    // the order (2026-11-07: the focus went on to the next row's field).
    const controls = spotControls(panel);
    const control = findSpot(controls, place.focus) ?? findSpot(controls, place.row);
    if (control && control !== active && (nowhere || window_.contains(active))) control.focus({ preventScroll: true });
  };
  const observer = new MutationObserver(keep);
  const stop = () => observer.disconnect();
  keep();
  observer.observe(panel, { childList: true, subtree: true, attributes: true, attributeFilter: ["disabled", "aria-busy"] });
  const timer = window.setTimeout(stop, 3000);
  const events = ["wheel", "touchstart", "keydown", "pointerdown"] as const;
  for (const name of events) window_.addEventListener(name, stop, { passive: true });
  return () => {
    stop();
    window.clearTimeout(timer);
    for (const name of events) window_.removeEventListener(name, stop);
  };
}
