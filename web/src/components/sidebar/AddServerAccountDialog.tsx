import { useEffect, useRef, useState, type FormEvent, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { carryLanguageToAddedAccount } from "@/i18n";
import { accountsNamed } from "@/lib/accountsNamed";
import { loadSession } from "@/lib/authSessionStore";
import { accountsToGive, listsSharedHere } from "@/lib/givenListKeys";
import { isPackagedClient } from "@/lib/packagedClient";
import { knownProfileAt } from "@/lib/addressChangeFollow";
import { activeProfileId, addServerProfile, profileAddress, profileAt, reachedAt } from "@/lib/profileRegistry";
import { openProfile } from "@/lib/profileSwitch";
import { beginAddingAccount, endAddingAccount } from "@/lib/serverAccounts";
import { startServerConnect } from "@/lib/switcherLists";
import { answeringServer, typedServerAddress, UNREADABLE_SERVER_ADDRESS } from "@/lib/typedServerAddress";
import { isActiveServerOrigin, serverIdentity, serverOrigin } from "@/lib/serverOrigin";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { useClosedForLink } from "@/lib/productWindows";
import { styles } from "./sidebarStyles";

/**
 * "Add another account": an account on another Leafen server, signed in on that
 * server itself. The server's address — read as the first install
 * reads one, so it needs no scheme — is checked, kept in the menu, and opened
 * for its sign-in (an invite link at its page — its invitation the way in, the
 * person landing where it leads once they allow it); a page a server serves asks
 * there to list that account's workspaces here (lib/switcherLists.ts). The
 * address of a server an account here is signed in on already — the one open
 * now or another in the menu — signs in another account on it, as that
 * server's own "내 다른 계정 추가" does, and never just opens the account there
 * (2026-11-29: a known server's address opened its account with no sign-in).
 * A link of this very server — an invitation to another of its workspaces —
 * opens here, where the account signed in takes it if it is theirs
 * (takeSignupInvitation.ts; 2026-12-02: the app had no other place to open one).
 * In a browser it says which accounts here that server's page will list too,
 * as that server's own question names the ones there (ServerConnectConsent.tsx).
 */
export function AddServerAccountDialog({ onClose, returnFocusRef }: { onClose: () => void; returnFocusRef?: RefObject<HTMLElement | null> }) {
  const { t, i18n } = useTranslation("sidebar");
  const [address, setAddress] = useState("");
  const [shares, setShares] = useState(!isPackagedClient());
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const dialog = useRef<HTMLFormElement>(null);
  // A modal layer: Escape closes it, and only it, unless it is busy.
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialog, modalOwned: () => [dialog.current?.parentElement],
    returnFocusRef, onEscape: () => { if (!busy) onClose(); } });
  // A link going to a place here closes it as Escape does (closeWindowsForLink), unless it is busy.
  useClosedForLink(() => { if (!busy) onClose(); });
  // The administrator turned the lists off: that server's page gets none.
  useEffect(() => {
    if (!isPackagedClient()) void listsSharedHere().then(setShares);
  }, []);
  const shown = shares ? accountsNamed(accountsToGive(typedServerAddress(address).origins[0] ?? ""), i18n.language) : "";

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { origins, path } = typedServerAddress(address);
    if (origins.length === 0) {
      setError(t(UNREADABLE_SERVER_ADDRESS));
      return;
    }
    // This very server, at any address it answers at or forwards from: its link opens here, else another account on it.
    if (origins.some((origin) => origin === serverIdentity() || isActiveServerOrigin(origin))) {
      onClose();
      if (path && !path.startsWith("/setup")) {
        endAddingAccount();
        if (isPackagedClient()) openProfile(activeProfileId(), "", path);
        else window.location.assign(path);
        return;
      }
      beginAddingAccount();
      return;
    }
    setBusy(true);
    setError("");
    const found = await answeringServer(origins);
    if (!("origin" in found)) {
      setBusy(false);
      setError(t(found.failure === "plain" ? "profiles.plainAddressRefused" : "profiles.notLeafen"));
      return;
    }
    // That server's screens before the account has a language — its sign-in,
    // an invitation, a setup — read in this account's (lib/firstRunLanguage.ts).
    carryLanguageToAddedAccount(loadSession()?.user.id ?? "");
    // A server already known, at the address it moved to, is that account (addressChangeFollow.ts).
    const known = await knownProfileAt(found.origin);
    if (known && known === serverIdentity()) {
      onClose();
      // This page's own server, which moved: the app's page starts again there, nothing answering it where it was.
      if (isPackagedClient() && profileAddress(known) !== serverOrigin()) openProfile(known, "", "", false, true);
      else beginAddingAccount();
      return;
    }
    // A server in the menu with an account on it (signed in there, or its
    // list shared with this page): another account signs in there. An invite
    // or setup link still opens its own page.
    const listed = profileAt(known || found.origin);
    if (listed && (listed.email || listed.name || listed.listKey) && !path) {
      onClose();
      // A browser leaves this server's page: its "계정 추가" isn't kept to open again on coming back.
      if (!isPackagedClient()) endAddingAccount();
      openProfile(listed.id, "", "", false, true);
      return;
    }
    const profile = addServerProfile(known || found.origin);
    if (!profile) {
      setBusy(false);
      return;
    }
    const origin = reachedAt(profile);
    // That server's own sign-in or workspace takes over: this server's "계정
    // 추가" window is done, and isn't kept to open again on coming back
    // (2026-11-05: in the app it stayed over the workspace of a server
    // already signed in).
    endAddingAccount();
    const signedIn = loadSession();
    // A browser hands its sign-in over to the server added; the app opens it
    // and signs in there, keeping that sign-in in the keychain. A setup link
    // opens that server's setup with its code, as opening it would: a server
    // not set up has no sign-in to take one (2026-11-07: its code was left out).
    if (!isPackagedClient() && signedIn && !path.startsWith("/setup")) {
      await startServerConnect(signedIn, origin, path);
      return;
    }
    openProfile(profile.id, "", path);
  }

  return (
    <div className={styles.pendingSignOutBackdrop} style={{ zIndex }} role="presentation" onMouseDown={(event) => {
      if (event.target === event.currentTarget && !busy) onClose();
    }}>
      <form
        ref={dialog}
        className={styles.pendingSignOutDialog}
        role="dialog"
        aria-modal="true"
        aria-labelledby="add-server-account-title"
        noValidate
        onSubmit={(event) => void submit(event)}
      >
        <h2 id="add-server-account-title">{t("profiles.addTitle")}</h2>
        <p>{t("profiles.addDescription")}</p>
        <label className={styles.addServerLabel} htmlFor="add-server-address">{t("profiles.serverAddress")}</label>
        <input
          ref={input}
          autoFocus={fieldFocusOnOpen()}
          id="add-server-address"
          className={styles.addServerInput}
          type="url"
          inputMode="url"
          autoComplete="url"
          placeholder="https://leafen.example.com"
          value={address}
          onChange={(event) => { setAddress(event.target.value); setError(""); }}
          disabled={busy}
          required
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? "add-server-error" : undefined}
        />
        {error ? <p id="add-server-error" className={styles.addServerError} role="alert">{error}</p> : null}
        {shown ? <p className={styles.addServerShares} data-add-server-shares>{t("profiles.addShares", { account: shown })}</p> : null}
        <div className={styles.pendingSignOutActions}>
          <button type="button" className={styles.pendingSignOutCancel} onClick={onClose} disabled={busy}>
            {t("profiles.cancel")}
          </button>
          <button type="submit" className={styles.addServerContinue} disabled={busy}>
            {t("profiles.continue")}
          </button>
        </div>
      </form>
    </div>
  );
}
