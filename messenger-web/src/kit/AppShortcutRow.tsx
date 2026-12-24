// An app's shortcut on a message, a row of the message's menu: the app's
// picture, what it does and whose it is, on one line.
import { AppMark } from "../apps/AppMark";
import type { AppLine } from "./useOffers";

export function AppShortcutRow({ shortcut, app, onPick }: { shortcut: { name: string }; app?: AppLine; onPick: () => void }) {
  return (
    <button type="button" role="menuitem" onClick={onPick}>
      <AppMark app={app} size={20} />
      <span>{shortcut.name}</span>
      <small className="m-dim">{app?.name}</small>
    </button>
  );
}
