import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type {
  AccountProfile,
  AccountProfileMutationInput,
} from "@/authWire.generated";
import { newId } from "@/lib/ids";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import { saveSessionIfCurrent } from "@/lib/authSessionStore";
import { readAccountOrganizationPolicies } from "@/lib/organizationManagedUserPolicies";
import { organizationModule } from "@/lib/organizationModule";
import { useOptionalProductToast } from "@/lib/productToast";
import type { Session } from "@/types";

function sessionContext(session: Session) {
  return `${session.user.id}\u0000${session.sessionId ?? session.token}`;
}

type PendingProfileMutation = {
  avatar: string;
  displayName: string;
  input: AccountProfileMutationInput;
};

export function useAccountProfile(
  session: Session,
  onSession: (session: Session) => void,
) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [snapshot, setSnapshot] = useState<AccountProfile | null>(null);
  const [avatar, setAvatarState] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // An organization managing the person may keep their name and photo; while
  // its rule could not be read they wait for it (held), unsaid.
  const [locked, setLocked] = useState(false);
  const [held, setHeld] = useState(false);
  const lifecycleGeneration = useRef(0);
  const readGeneration = useRef(0);
  const readAbort = useRef<AbortController | null>(null);
  // The profile as last read or saved, and whose it is.
  const kept = useRef<{ profile: AccountProfile; context: string } | null>(null);
  const lane = useRef<Promise<void>>(Promise.resolve()), photos = useRef(0), shown = useRef(true);
  const notices = useOptionalProductToast();
  const currentSession = useRef(session);
  const pending = useRef<PendingProfileMutation | null>(null);
  currentSession.current = session;

  const isCurrent = useCallback((generation: number, context: string) => (
    lifecycleGeneration.current === generation
      && sessionContext(currentSession.current) === context
  ), []);

  const apply = useCallback((profile: AccountProfile, context: string) => {
    kept.current = { profile, context };
    setSnapshot(profile);
    setAvatarState(profile.avatar);
  }, []);

  const refresh = useCallback(async (activeSession: Session = session) => {
    const generation = lifecycleGeneration.current;
    const issued = ++readGeneration.current;
    const context = sessionContext(activeSession);
    const controller = new AbortController();
    readAbort.current?.abort();
    readAbort.current = controller;
    const current = () => (
      isCurrent(generation, context) && readGeneration.current === issued
    );
    // Read again behind what is known already, its fields stay to be pressed and typed in.
    setLoading(kept.current?.context !== context);
    setError("");
    try {
      const profile = await api.readAccountProfile(activeSession, controller.signal);
      // The organizations managing an account are the organization module's.
      const policies = organizationModule()
        ? await readAccountOrganizationPolicies(activeSession, controller.signal).catch(() => undefined)
        : null;
      if (current()) {
        apply(profile, context);
        setLocked(policies ? !policies.profileChanges : false);
        setHeld(policies === undefined);
      }
      return profile;
    } catch (caught) {
      // A failure says why and what to do next, as the account's other
      // settings do (2026-11-06: a restored server's "reload from the server"
      // read only as "프로필을 변경하지 못했습니다.").
      if (current()) setError(productErrorMessage(caught, "accountProfile.read"));
      return null;
    } finally {
      if (current()) {
        readAbort.current = null;
        setLoading(false);
      }
    }
  }, [apply, isCurrent, session, t]);

  useEffect(() => {
    const generation = ++lifecycleGeneration.current;
    pending.current = null;
    shown.current = true;
    void refresh();
    return () => {
      shown.current = false;
      readAbort.current?.abort();
      readAbort.current = null;
      if (lifecycleGeneration.current === generation) lifecycleGeneration.current += 1;
      readGeneration.current += 1;
    };
  }, [refresh]);

  function setAvatar(value: string) {
    setAvatarState(value);
    pending.current = null;
    setError("");
  }

  // One saved after another, in the order they were made, each on what the one before it left. A name saves as its field
  // is left, so the press that leaves it still does what it pressed; only a photo holds the picture's button. One goes
  // on where the settings close behind it, a refusal then said in a notice.
  function save(next: { displayName?: string; avatar?: string }) {
    const asked = session, context = sessionContext(asked);
    const photo = next.avatar === undefined ? 0 : 1;
    photos.current += photo;
    setBusy(photos.current > 0);
    setError("");
    lane.current = lane.current.then(() => send(next, asked, context)).finally(() => {
      photos.current -= photo;
      setBusy(photos.current > 0);
    });
    return lane.current;
  }

  async function send(next: { displayName?: string; avatar?: string }, asked: Session, context: string) {
    const from = kept.current?.context === context ? kept.current.profile : null;
    if (!from || sessionContext(currentSession.current) !== context) return;
    const wanted = { displayName: (next.displayName ?? from.displayName).trim(), avatar: (next.avatar ?? from.avatar).trim() };
    const retained = pending.current;
    const input = retained && retained.displayName === wanted.displayName && retained.avatar === wanted.avatar
      ? retained.input : { requestId: `profile-${newId()}`, baseRevision: from.revision, ...wanted };
    pending.current = { ...wanted, input };
    try {
      const { profile } = await api.saveAccountProfile(asked, input);
      if (sessionContext(currentSession.current) !== context) return;
      pending.current = null;
      apply(profile, context);
      const now = currentSession.current, nextSession = { ...now, user: { ...now.user, name: profile.displayName } };
      if (!await saveSessionIfCurrent(now, nextSession)) return;
      onSession(nextSession);
    } catch (caught) {
      const said = productErrorMessage(caught, "accountProfile.update");
      // Said beside its field while that is this account's still; another account's took its place, in a notice.
      if (shown.current && sessionContext(currentSession.current) === context) setError(said);
      else notices?.notify(said, "error");
    }
  }

  return {
    avatar,
    busy,
    error,
    held,
    loading,
    locked,
    refresh,
    save,
    setAvatar,
    snapshot,
  };
}
