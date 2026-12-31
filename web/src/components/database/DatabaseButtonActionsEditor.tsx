import { useEffect, useRef, useState } from "react";
import type { GraphProperty } from "@/contentGraph";
import type { AutomationAction, DbProperty, DbView, Page } from "@/lib/types";
import { AutomationActionEditor } from "@/components/automation/AutomationActionEditor";
import { AutomationFloatingMenus } from "@/components/automation/AutomationActionMenus";
import { databaseButtonActions, databaseButtonConfig } from "@/lib/databaseButtonConfig";
import { propertyHoldsWords } from "@/lib/propertyBase";
import { saysTheSame, settingsTogether, sortedJson, spacesAsTyped } from "@/lib/settingsTogether";
import { TYPED_DRAFT_SAVE_MS } from "@/lib/useTypedDraftSave";
import { databaseAutomationEditorBounds } from "./databaseAutomationPanelModel";

// How many of the actions given lately a read may still be of.
const HELD = 16;

/**
 * A button property's actions as they are set — from its column's menu, its
 * "자동화 편집" window, or its settings on a row page or a phone. What is typed
 * in an action's fields shows at once and the next key builds on it, as
 * a person expects of what they type: the actions are this editor's while it
 * is open, so what is read back meanwhile (a save's answer, or a read from
 * before it) never puts an older value under the next key; what another sets
 * in them comes in beside it, both ones' words kept (settingsTogether.ts). The
 * change saves onto the property as it is then, as a field is left, once typing stops, as
 * an action is added or taken away, as the editor closes or the window is
 * hidden; a property no longer a button by then keeps what it became.
 */
export function DatabaseButtonActionsEditor({ property, current, onSave, properties, pages, views, newWhenEmpty }: {
  property: GraphProperty;
  /** The property as it is now, which the change is saved onto. */
  current(): GraphProperty | undefined;
  onSave(property: GraphProperty): void;
  properties: DbProperty[];
  pages: Page[];
  views?: DbView[];
  newWhenEmpty?: boolean;
}) {
  const [actions, setActions] = useState(() => databaseButtonActions(property));
  // `on`, the actions these were set over; `held`, those the property had or was given here, a read of which is no one else's.
  const draft = useRef({ actions, on: actions, held: [actions], timer: 0, unsaved: false });
  /** Takes in the actions as the property has them now, where another set them; whether it did. */
  const take = (now: AutomationAction[]) => {
    const state = draft.current;
    if (state.held.some((held) => saysTheSame(held, now))) return false;
    const theirs = spacesAsTyped(state.on, now);
    state.actions = settingsTogether({ actions: state.on }, { actions: state.actions }, { actions: theirs },
      { words: true, holdsWords: propertyHoldsWords(properties) }).actions;
    state.on = theirs;
    state.held = [...state.held.slice(-HELD), now];
    return true;
  };
  const shown = databaseButtonActions(property);
  useEffect(() => { if (take(shown)) setActions(draft.current.actions); }, [shown]); // eslint-disable-line react-hooks/exhaustive-deps
  const save = useRef(() => {});
  save.current = () => {
    const state = draft.current;
    window.clearTimeout(state.timer);
    if (!state.unsaved) return;
    state.unsaved = false;
    const live = current();
    if (live?.type !== "button") return;
    if (take(databaseButtonActions(live))) setActions(state.actions);
    state.on = state.actions;
    state.held = [...state.held.slice(-HELD), state.actions];
    // Typed and taken out again, nothing is changed: written all the same, it would go over what another sets meanwhile.
    const config = databaseButtonConfig(live, state.actions);
    if (sortedJson(config) !== sortedJson(live.config)) onSave({ ...live, config });
  };
  useEffect(() => {
    const onHidden = () => { if (document.visibilityState === "hidden") save.current(); };
    const onPageHide = () => save.current();
    document.addEventListener("visibilitychange", onHidden);
    window.addEventListener("pagehide", onPageHide);
    return () => {
      document.removeEventListener("visibilitychange", onHidden);
      window.removeEventListener("pagehide", onPageHide);
      save.current();
    };
  }, []);
  function change(next: AutomationAction[]) {
    const state = draft.current;
    // An action added or taken away saves right after the press, not once typing stops, so its column's head
    // says at once whether one is unfinished.
    const counted = next.length !== state.actions.length;
    state.actions = next;
    state.unsaved = true;
    setActions(next);
    window.clearTimeout(state.timer);
    state.timer = window.setTimeout(() => save.current(), counted ? 0 : TYPED_DRAFT_SAVE_MS);
  }
  // Its own box is no box: the editor lays out in its place as before.
  return <div style={{ display: "contents" }} onBlur={() => save.current()}>
    <AutomationFloatingMenus.Provider value={true}>
      <AutomationActionEditor surface="database_button" bounds={databaseAutomationEditorBounds} actions={actions}
        properties={properties} pages={pages} views={views} newWhenEmpty={newWhenEmpty}
        readActions={() => draft.current.actions} onChange={change} />
    </AutomationFloatingMenus.Provider>
  </div>;
}
