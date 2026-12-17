// The one way a service leads the server's administrator to the server's
// management page (/server), the pages' own: a line in the service's menu,
// where the original keeps its administration, shown to that person alone.
// Who administers the server is the server's one answer every app reads —
// the account's state (GET /account/state, internal/app/account_password_state.go),
// by the same check the page's own routes make — never a service's own
// administrators (a workspace's, an organization's). The line goes in the
// same tab, in a browser or the Leafen app's window, to the page's address
// that names where it was come from (web/src/components/settings/settingsWindowModel.ts
// legacyServerAdminAddress), so the page's own way back returns to the
// service's place, as the browser's back does. Services link to no other
// service from it.
import { useEffect, useState } from "react";
import { API_ROOT, fetchSignedIn } from "./signedInRequests";

/**
 * The server's management page, at its address naming this place to come back to: at its start, or at one of its
 * items, named as the page names it in English ("backups").
 */
export function serverAdminFromHere(item = "server-admin"): string {
  const here = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  return `/settings/${encodeURIComponent(item)}?from=${encodeURIComponent(here)}`;
}

// Asked once a page; one that failed is asked again next time.
let asked: Promise<boolean> | null = null;

/** Whether the person signed in here administers the server. */
export function readServerAdministrator(): Promise<boolean> {
  asked ??= fetchSignedIn(`${API_ROOT}/account/state`)
    .then(async (response) => {
      if (!response.ok) throw new Error(`account state ${response.status}`);
      return ((await response.json()) as { administrator?: unknown }).administrator === true;
    })
    .catch(() => {
      asked = null;
      return false;
    });
  return asked;
}

/** Whether the person signed in here administers the server, false until read. */
export function useServerAdministrator(): boolean {
  const [administrator, setAdministrator] = useState(false);
  useEffect(() => {
    let current = true;
    void readServerAdministrator().then((answer) => current && setAdministrator(answer));
    return () => {
      current = false;
    };
  }, []);
  return administrator;
}
