import type { AppLoginAsked, AppLoginCame } from "../../../shared-web/src/appLogins";
import { isPackagedClient, isPhoneApp } from "../../../shared-web/src/packagedOrigins";
import { randomUUID } from "./browserCrypto";

// An app's login that comes back to the person's own computer, gone through by
// the Leafen app for a place the app has in one of its own pages
// (desktop/app_logins_page.go): the place says what its server has the app
// open and wait for, and hears what came back. The app asks its person first,
// on the page the browser is left at, whether that server gets it.

/** Whether the app this page is in goes through such logins: a computer's, never a phone's. */
export const shellTakesAppLogins = (): boolean => isPackagedClient() && !isPhoneApp();

const call = async (method: string, ...values: unknown[]): Promise<unknown> => (await import("@wailsio/runtime")).Call.ByName(`main.AppLogins.${method}`, ...values);

/** The logins one place has its page's app go through, by the place's own names for them. */
export function appLoginsOf(server: string, user: () => string, says: (id: number, query: string) => void) {
  const under = new Map<number, string>();
  const drop = (id: number) => {
    const name = under.get(id);
    under.delete(id);
    if (name) void call("Ends", name).catch(() => undefined);
  };
  return {
    goes(id: number, asked: AppLoginAsked): void {
      const name = randomUUID(), { start, path, host, expects } = asked;
      under.set(id, name);
      void call("Goes", name, { server, user: user(), start, path, host, expects })
        .then((query) => { if (under.has(id)) says(id, typeof query === "string" ? query : ""); }, () => { if (under.delete(id)) says(id, ""); });
    },
    came(id: number, came: Partial<AppLoginCame>): void {
      const name = under.get(id);
      under.delete(id);
      if (name) void call("Came", name, came.account ?? "", came.app ?? "", came.held === true).catch(() => undefined);
    },
    ends: drop,
    /** The place is gone, and with it whoever waited. */
    over: () => { for (const id of [...under.keys()]) drop(id); },
  };
}
