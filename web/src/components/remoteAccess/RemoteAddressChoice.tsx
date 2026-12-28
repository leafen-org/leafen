"use client";

import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { FirstRunScreen } from "@/components/firstInstall/FirstRunScreen";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { settlePhoneOffer } from "@/lib/phoneOffer";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { useViewEntryFocus } from "@/lib/viewEntryFocus";
import { refreshRuntimeConfig } from "@/lib/runtimeConfigService";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { useDeviceCode } from "@/lib/useDeviceCode";
import { useQRCode } from "@/lib/useQRCode";
import type { Session } from "@/types";
import { X } from "../icons";
import { UploadProgressBar } from "../import/UploadProgressBar";
import { RemoteAddressOwnWay } from "./RemoteAddressOwnWay";
import { useAddressStepPlace } from "./addressStepPlace";
import { addressBrokenIn, addressIn, type TunnelStatus } from "./addressStepStatus";
import { OutsideAddressGuide } from "./OutsideAddressGuide";
import { TailscaleAddressGuide } from "./TailscaleAddressGuide";
import { tailscaleReason, tunnelChangeMessage, type ServerReach } from "./remoteAddressPrompt";
import styles from "./RemoteAddressChoice.module.css";
import { useOutsideOpener } from "@/lib/outsideOpener";
import { useNetworkCheck } from "./networkCheck";
import { followTunnel, tellTunnel } from "./tunnelAcrossTabs";
import { RemoteAddressDomainForm, RemoteAddressDomainWait } from "./RemoteAddressDomainStep";
import { AddressLiveNote } from "./AddressLiveNote";
import { TunnelFailureDetails } from "./TunnelFailureDetails";
import { tunnelFailureLine } from "./tunnelFailureLine";
import { displayDateTime } from "@/lib/displayDate";
import { QuickAddressNote } from "./QuickAddressNote";
import { listed } from "@/lib/sentenceGap";
import { sameNetworkOrigin } from "@/lib/sameNetworkOrigin";
import { agentConnectAddress } from "@/lib/agentConnection";
import { serverOrigin } from "@/lib/serverOrigin";
import { serverComputerContext } from "@/lib/serverComputer";
import { FirstRunLater } from "@/components/firstSetup/FirstRunLater";

type Step = "checking" | "choose" | "own" | "domain" | "domainCheck" | "ownTunnel" | "tailscale" | "quick" | "done" | "configured";

/**
 * Choosing the server's outside address once, when something first needs one: agents on the internet, phones and
 * people outside reach the server only at an address of its own. One thing is decided here: whether it opens from
 * anywhere. The recommended way is the one large button — a free public address from the administrator's own
 * Tailscale, signed in right here — and under the choices an example of what an address does (OutsideAddressGuide); once
 * chosen, a QR opens the sign-in on a phone and the moving guide under it shows the phone's and Tailscale's screens
 * (TailscaleAddressGuide). Under the large button their own domain is a small choice in sight from the start, given
 * and checked right here as Settings' "내 주소" is (a first setup's screen never leaves for Settings); a quick try with
 * no account whose address changes is folded under "다른 방법", over the example. "나중에" is a small one that says
 * what waiting costs; it is not kept: the next thing that needs an address asks again. Opening, the screen measures the network: where Tailscale can't be used (a closed network,
 * Tailscale blocked) it hands the address to an agent instead (RemoteAddressOwnWay), and notices when the agent has
 * set one. A company's server (server_tunnel_company.go) opens on its own address the same way, with Tailscale and
 * its own settings under "다른 방법" — also when another way is asked for over the start settings' address.
 */
export function RemoteAddressChoice({ session, workspaceId, startAddress = "", screen = false, onClose }: {
  session: Session;
  /** A first run's step: the sign-in screen's panel over the whole window, without a close (FirstRunScreen). */
  screen?: boolean;
  /** The workspace an agent's connection code is for, when the screen hands the address to an agent. */
  workspaceId?: string;
  /** The address the start settings give, known to be the server's before its state is read (a first run's step). */
  startAddress?: string;
  /** Closes the screen, with the outside address when one came up. */
  onClose: (address?: string) => void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const [step, setStep] = useState<Step>(startAddress ? "configured" : "checking");
  // The network's measure: undefined until it ends, null where it failed or was cut.
  const [reach, setReach] = useState<ServerReach | null | undefined>(undefined);
  // The check ran out of time: the choices come, and the step says so.
  const [checkCut, setCheckCut] = useState(false);
  const [status, setStatus] = useState<TunnelStatus | null>(startAddress ? { mode: "off", configured: startAddress, configuredInUse: true } as TunnelStatus : null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A domain of the administrator's own, and the step "뒤로" goes back to
  // from it, from Tailscale or from a quick try.
  const [domain, setDomain] = useState("");
  // A Cloudflare tunnel of one's own that brings the domain here: its token, never shown back.
  const [token, setToken] = useState("");
  const [from, setFrom] = useState<Step>("choose");
  // "다른 방법" stays open coming back from a way opened in it.
  const [otherWays, setOtherWays] = useState(false);
  const alive = useRef(true);
  useEffect(() => () => { alive.current = false; }, []);

  const close = useCallback(() => onClose(step === "configured" ? status?.configured : step === "done" ? addressIn(status) : undefined),
    [onClose, status, step]);
  const { zIndex } = useOverlayLayer(!screen, { kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: close });
  // The dialog's step takes the focus as it opens, once it is drawn (it opens
  // still checking, with no choice yet), and as each step replaces the last;
  // the full-screen first-run step does the same in FirstRunLayer.
  useViewEntryFocus(bodyRef, step, { enabled: !screen });
  // Where the step shows from as one view replaces another, and "나중에" kept where
  // it stood when the check ends on the own way's screen (addressStepPlace.ts).
  const firstChoice = useRef<HTMLButtonElement>(null);
  const holdLater = useAddressStepPlace(step, screen, dialogRef, firstChoice);

  // A Tailscale sign-in already under way picks up where it is; otherwise
  // the network decides the layout, as
  // it is measured in sight, within a limit (networkCheck.ts).
  const afterCheck = (measured: ServerReach | null) => {
    // The server's way (setup_address_way.go): a company's server is offered its own address first.
    const own = Boolean(measured && measured.way !== "tailscale");
    if (own) holdLater();
    setStep(own ? "own" : "choose");
  };
  useNetworkCheck<TunnelStatus>(session, {
    status: (next) => {
      if (next) {
        tellTunnel(session.user.id, next);
        setStatus(next);
      }
      // The start settings' address while it is the server's: said, another way choosable over it,
      // where the measure behind it sends a first open, or on "checking" until it ends. Another way asked for
      // before this answer came stands: opened saying the address, the step is on "checking" by that press alone.
      if (next?.configured && next.configuredInUse) {
        setStep((now) => (startAddress && now === "checking" ? now : "configured"));
        return true;
      }
      // Opened as the start settings' while another way was chosen since: as with none said.
      if (next) setStep((now) => (now === "configured" ? "checking" : now));
      // An address saved and looked at since: what was found there, and the way back to change it.
      if (addressIn(next) && next?.addressCheck) {
        setStep("done");
        return false;
      }
      if (next?.mode === "tailscale") setStep(next.state === "on" && next.url ? "done" : "tailscale");
      else return true;
      return false;
    },
    ended: (measured, cut) => {
      setReach(measured);
      setCheckCut(cut);
      if (step !== "configured") afterCheck(measured);
    },
  });

  // Handed to an agent, or given here, the screen notices the address set and
  // its check; an agent's `leafen tailscale` or `leafen address` from the
  // terminal is followed from the choice as well.
  // While Tailscale or a quick tunnel opens, the screen follows it, a little
  // more often. One of the person's tabs asks for all of them, in sight or for
  // a while behind (followTunnel; 2026-11-13: every tab asked every three seconds).
  // A saved address its check found broken is followed too, so it says when it comes right.
  const following = step === "own" || step === "domainCheck" || step === "choose" || step === "done" && addressBrokenIn(status) ? 3000
    : step === "tailscale" || step === "quick" || step === "ownTunnel" ? 2000 : 0;
  const stepNow = useRef(step), statusNow = useRef(status);
  stepNow.current = step;
  statusNow.current = status;
  // The broken address "뒤로" was pressed on: the choices stay for another one until it comes right.
  const leftAddress = useRef("");
  useEffect(() => {
    if (!following) return undefined;
    return followTunnel(session.user.id, following, () => request<TunnelStatus>("/admin/tunnel", { method: "GET" }, session),
      (value) => {
        const next = value as TunnelStatus;
        const at = stepNow.current;
        if (!alive.current || (at !== "own" && at !== "domainCheck" && at !== "choose" && at !== "tailscale" && at !== "quick"
          && at !== "ownTunnel" && at !== "done")) return;
        const before = statusNow.current;
        setStatus(next);
        // What every other screen says of the address follows as it comes right.
        if (at === "done") {
          if (addressBrokenIn(before) !== addressBrokenIn(next)) void refreshRuntimeConfig();
          return;
        }
        // A tunnel of one's own is done once connected and its address checked (server_address_tls.go).
        if (at === "ownTunnel") {
          if (next.state === "on" && next.url && next.addressCheck) {
            setStep("done");
            void refreshRuntimeConfig();
          }
        } else if (at === "tailscale" || at === "quick") {
          if (next.state === "on" && next.url) {
            setStep("done");
            void refreshRuntimeConfig();
          }
        } else if (next.mode === "address" && next.addressCheck && (next.address !== leftAddress.current || !addressBrokenIn(next))) {
          setStep("done");
          void refreshRuntimeConfig();
        } else if (next.mode === "tailscale") {
          setStep(next.state === "on" && next.url ? "done" : "tailscale");
          if (next.state === "on") void refreshRuntimeConfig();
        }
      });
  }, [following, session]);

  const readAgain = useCallback(() => {
    void request<TunnelStatus>("/admin/tunnel", { method: "GET" }, session).then((next) => { if (alive.current && stepNow.current === "done") setStatus(next); }, () => undefined);
  }, [session]);
  const openDomain = () => {
    setFrom(step);
    setError("");
    setStep("domain");
  };

  async function applyDomain() {
    setBusy(true);
    setError("");
    const tunnel = token.trim();
    try {
      const next = await request<TunnelStatus>("/admin/tunnel", { method: "PUT", body: JSON.stringify(tunnel
        ? { mode: "token", token: tunnel, address: domain.trim() } : { mode: "address", address: domain.trim() }) }, session);
      tellTunnel(session.user.id, next);
      setStatus(next);
      setToken("");
      if (tunnel) {
        setStep("ownTunnel");
      } else if (next.addressCheck) {
        setStep("done");
        void refreshRuntimeConfig();
      } else {
        setStep("domainCheck");
      }
    } catch (failure) {
      setError(tunnelChangeMessage(failure, t, tunnel ? "token" : "address"));
    } finally {
      setBusy(false);
    }
  }

  async function start(mode: "tailscale" | "quick") {
    setBusy(true);
    setError("");
    if (mode === "tailscale") outside.prepare();
    setFrom(step);
    try {
      const next = await request<TunnelStatus>("/admin/tunnel", { method: "PUT", body: JSON.stringify({ mode }) }, session);
      tellTunnel(session.user.id, next);
      setStatus(next);
      setStep(mode);
    } catch (failure) {
      outside.settle();
      setError(settingsErrorMessage(failure, t("serverConsole:remoteChoice.failed")));
    } finally {
      setBusy(false);
    }
  }

  // While Tailscale, a quick tunnel or a domain's check opens, "뒤로" and
  // "나중에" turn it off and go back a step or on without one, as the domain
  // step's "뒤로" goes back (2026-11-03 audit: once Tailscale was chosen,
  // nothing left the screen, Escape and reloading included).
  async function leave(to: Step | "later") {
    setBusy(true);
    setError("");
    try {
      const next = await request<TunnelStatus>("/admin/tunnel", { method: "PUT", body: JSON.stringify({ mode: "off" }) }, session);
      tellTunnel(session.user.id, next);
      setStatus(next);
      outside.settle();
      if (to === "later") onClose();
      else setStep(to);
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("serverConsole:tunnel.applyFailed")));
    } finally {
      setBusy(false);
    }
  }
  const leaveButtons = (back: Step) => (
    <div className={styles.handoff} data-remote-leave>
      <button type="button" className={styles.laterLink} disabled={busy} onClick={() => void leave(back)}>{t("common:actions.back")}</button>
      <button type="button" className={styles.laterLink} disabled={busy} onClick={() => void leave("later")}>{t("serverConsole:remoteChoice.later")}</button>
    </div>
  );
  // Each wait shows it is going (the audit's few still seconds of measuring the network).
  const waiting = (label: string) => <UploadProgressBar className={styles.waiting} label={label} progress={{ phase: "preparing", percent: 0 }} />;
  const waitingAt = status?.tailscaleLogin || status?.tailscaleAllow || "";
  const outside = useOutsideOpener(step === "tailscale" ? waitingAt : "", step === "done");
  const signInPicture = useQRCode(step === "tailscale" ? waitingAt : "");
  const doneAddress = addressIn(status);
  // Turned off meanwhile — in Settings, by an agent — there is no address left to end on, and nothing to press:
  // the step asks again, as it would opened now.
  const addressGone = step === "done" && !doneAddress;
  useLayoutEffect(() => {
    if (!addressGone) return;
    if (status?.configured && status.configuredInUse) setStep("configured");
    else afterCheck(reach ?? null);
    // Asked once as the address goes, with what was measured as the step opened.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [addressGone]);
  // The phone that scans it joins this account there (account_device_codes.go).
  // A saved address that does not answer yet is not offered as open: no "has a public address" title, no QR.
  const addressBroken = addressBrokenIn(status);
  const { code: phoneCode } = useDeviceCode(session, step === "done" && Boolean(doneAddress) && !addressBroken);
  const addressPicture = useQRCode(step === "done" && doneAddress && phoneCode
    ? `${doneAddress.replace(/\/+$/u, "")}/device/${phoneCode.code}` : "");
  // Its phone QR is the phone a first setup on a local address held back (PhoneOfferLater).
  useEffect(() => {
    if (addressPicture) settlePhoneOffer(session.user.id);
  }, [addressPicture, session.user.id]);

  // Devices on the same network get in already where the server opens at a LAN address (sameNetworkOrigin).
  const network = sameNetworkOrigin();
  // What the start settings' address does for agents is the agents' screen's own rule (agentConnectAddress): one
  // that isn't encrypted takes none, and agents connect at the address this page opened at where that one takes them.
  const configuredAgents = status?.configured ? agentConnectAddress(status.configured, serverOrigin()) : null;
  const configuredAgentsAt = !configuredAgents ? "" : configuredAgents.unencryptedPublic ? "here"
    : configuredAgents.limit === "https-required" ? "none" : "address";
  const title = t(step === "configured" ? "serverConsole:remoteChoice.configuredTitle" : step === "done" ? (addressBroken ? "serverConsole:remoteChoice.doneSavedTitle" : "serverConsole:remoteChoice.doneTitle")
    // The address field opened from a company's or closed network's screen
    // keeps that screen's title, not "외부에서도 열리게 할까요?".
    : step === "own" || (step === "domain" && from === "own")
      ? (reach?.way === "closed" || reach?.way === "company" ? "serverConsole:remoteChoice.closedTitle" : "serverConsole:remoteChoice.ownTitle")
      : "serverConsole:remoteChoice.title");
  const body = (
    <>
      <div className={styles.copy}>
        <h2 id={titleId}>{title}</h2>
        {step === "choose" || step === "checking" ? <p>{t(network ? "serverConsole:remoteChoice.bodyNetwork" : "serverConsole:remoteChoice.body", { address: network })}</p> : null}
        {step === "choose" && checkCut ? <p role="status" data-remote-check-cut>{t("serverConsole:remoteChoice.checkCut")}</p> : null}
        {step === "own" && reach ? (
          <p>{reach.way === "closed" ? t("serverConsole:remoteChoice.closedBody")
            : reach.way === "company" ? t("serverConsole:remoteChoice.companyBody")
              : t("serverConsole:remoteChoice.ownBody", { reason: tailscaleReason(t, reach) })}</p>
        ) : null}
      </div>
      {step === "own" && reach ? <RemoteAddressOwnWay session={session} reach={reach} workspaceId={workspaceId} screen={screen} onLater={() => onClose()}
        onTailscale={() => void start("tailscale")} onDomain={openDomain} /> : null}
      {/* While the network is measured the choices keep their room, so "나중에" is where it
          will stay: nothing comes up under a press (2026-11-05: a domain's box took its place). */}
      {step === "choose" || step === "checking" ? (
        <div className={styles.choices} data-checking={step === "checking" || undefined}>
          {step === "checking" ? (
            <div className={styles.checkingOver} role="status" data-remote-checking>
              <p>{t("serverConsole:remoteChoice.checking")}</p>
              {waiting(t("serverConsole:remoteChoice.checking"))}
            </div>
          ) : null}
          <button ref={firstChoice} type="button" className={styles.primaryChoice} disabled={busy || step === "checking"} data-remote-choice="tailscale"
            onClick={() => void start("tailscale")}>
            <strong>{t("serverConsole:remoteChoice.tailscaleChoice")}<span className={styles.badge}>{t("serverConsole:remoteChoice.recommended")}</span></strong>
            <span>{t("serverConsole:remoteChoice.tailscaleSteps")}</span>
            <span>{t("serverConsole:tunnel.tailscalePlan")}</span>
          </button>
          {/* Their own domain is a small choice in sight from the start, for a company's or home server with a
              way in already (port forwarding, a domain). A server seen as a company's never comes here: it
              opens on its own screen ("own", companyBody), so the two recommendations never meet. */}
          <button type="button" className={styles.smallChoice} disabled={busy || step === "checking"} data-remote-choice="domain" onClick={openDomain}>
            <strong>{t("serverConsole:remoteChoice.domain")}<span className={styles.badge}>{t("serverConsole:remoteChoice.domainRecommended")}</span></strong>
            <span>{t("serverConsole:remoteChoice.domainBody")}</span>
          </button>
          {/* The quick try, folded, stands with the choices, over the example: under it
              it and what it opens lay below a window's foot, not seen. */}
          <details className={styles.otherWays} open={otherWays} data-remote-other-ways
            onToggle={(event) => setOtherWays(event.currentTarget.open)}>
            <summary>{t("serverConsole:remoteChoice.otherWays")}</summary>
            <button type="button" className={styles.smallChoice} disabled={busy || step === "checking"} data-remote-choice="quick" onClick={() => void start("quick")}>
              <strong>{t("serverConsole:remoteChoice.quick")}</strong>
              <span>{t("serverConsole:remoteChoice.quickBody")}</span>
            </button>
          </details>
          {/* What an address does, before anything is chosen; the button to press is above it.
              It plays while the network is measured, but takes no focus until the choices come. */}
          <div className={styles.choiceGuide} data-remote-outside-guide inert={step === "checking"}>
            <OutsideAddressGuide look={screen ? "screen" : "dialog"} />
          </div>
          {/* Doing it is the way, "나중에" a small one that says what waiting costs —
              in the first run's step and Settings' dialog alike. */}
          <FirstRunLater screen={screen} className={styles.screenLater}>
            <button type="button" className={styles.laterLink} disabled={busy} data-remote-choice="later" onClick={() => onClose()}>
              {t("serverConsole:remoteChoice.later")}
            </button>
            <p className={styles.fact} data-first-run-skip-cost={screen || undefined}>{t(network ? "serverConsole:remoteChoice.skipCostNetwork" : "serverConsole:remoteChoice.skipCost")}</p>
          </FirstRunLater>
        </div>
      ) : null}
      {step === "tailscale" ? (
        <div className={styles.progress} role="status" data-remote-tailscale={status?.tailscaleLogin ? "login" : status?.tailscaleAllow ? "allow" : status?.tailscalePublishing ? "publishing" : "starting"}>
          <p data-remote-tailscale-opened={outside.opened || undefined}>
            {t(status?.tailscaleLogin ? (outside.opened ? "serverConsole:tunnel.tailscaleLoginOpened" : "serverConsole:tunnel.tailscaleLogin")
              : status?.tailscaleAllow ? (outside.opened ? "serverConsole:tunnel.tailscaleAllowOpened" : "serverConsole:tunnel.tailscaleAllow")
              : status?.tailscalePublishing ? "serverConsole:tunnel.tailscalePublishing" : "serverConsole:remoteChoice.starting")}
          </p>
          {/* Done only once the name is in the public DNS: a phone that scans the address sooner
              is told "no such server" for minutes more. */}
          {waitingAt ? null : waiting(t(status?.tailscalePublishing ? "serverConsole:tunnel.tailscalePublishing" : "serverConsole:remoteChoice.starting"))}
          {waitingAt ? (
            <div className={styles.handoff}>
              <a className={styles.openButton} href={waitingAt} target="_blank" rel="noopener noreferrer" onClick={outside.pressed}
                data-remote-tailscale-open>
                {t(outside.opened ? "serverConsole:tunnel.tailscaleOpenAgain" : "serverConsole:tunnel.tailscaleOpen")}
              </a>
              {/* The code opens what the step waits on: the sign-in, then the page that allows the address. */}
              {signInPicture ? (
                <figure className={styles.qr}>
                  <img src={signInPicture} alt={t(status?.tailscaleLogin ? "serverConsole:remoteChoice.signInQRAlt" : "serverConsole:remoteChoice.allowQRAlt")}
                    width={112} height={112} />
                  <figcaption>{t(status?.tailscaleLogin ? "serverConsole:remoteChoice.signInQR" : "serverConsole:remoteChoice.allowQR")}</figcaption>
                </figure>
              ) : null}
            </div>
          ) : null}
          {status?.failure && !waitingAt ? (
            <><p className={styles.note} data-tunnel-failure-line>{t("serverConsole:remoteChoice.tailscaleFailing")}</p><TunnelFailureDetails failure={status.failure} /></>
          ) : null}
          {leaveButtons(from)}
          <details className={styles.more} data-remote-more>
            <summary>{t("serverConsole:remoteChoice.details")}</summary>
            <p className={styles.fact}>{t("serverConsole:remoteChoice.tailscaleFact")}</p>
          </details>
        </div>
      ) : null}
      {/* What comes next on the phone and in Tailscale, shown while Leafen waits on them;
          beside the step, not in it, so the step's text styles stay out of the guide's. */}
      {step === "tailscale" ? (
        <div className={styles.guide} data-remote-tailscale-guide><TailscaleAddressGuide look={screen ? "screen" : "dialog"} /></div>
      ) : null}
      {step === "domain" ? (
        <RemoteAddressDomainForm domain={domain} token={token} door={status?.door} busy={busy} error={error}
          onDomain={(value) => { setDomain(value); setError(""); }} onToken={(value) => { setToken(value); setError(""); }}
          onApply={() => void applyDomain()} onBack={() => setStep(from)} />
      ) : null}
      {step === "domainCheck" || step === "ownTunnel" ? (
        <RemoteAddressDomainWait address={status?.address ?? domain.trim()} tunnel={step === "ownTunnel" && status?.state !== "on"}
          failure={status?.failure} failureKind={status?.failureKind} bar={waiting}>{leaveButtons("domain")}</RemoteAddressDomainWait>
      ) : null}
      {step === "quick" ? (
        <div className={styles.progress} role="status" data-remote-quick>
          <p>{t("serverConsole:remoteChoice.quickStarting")}</p>
          {waiting(t("serverConsole:remoteChoice.quickStarting"))}
          {/* Why it hasn't opened, as Settings › Server › Access from outside says it, the tunnel's own words folded
              (2026-12-02: a program that couldn't be fetched read only as "keeps trying"); not opened yet, the way back. */}
          {status?.failure ? <><p className={styles.note} data-remote-quick-failing={status.failureKind || "unknown"}>
            {status.failureKind && status.failureKind !== "stopped" ? tunnelFailureLine(t, status.failureKind) : t("serverConsole:remoteChoice.quickFailing")}</p>
          <TunnelFailureDetails failure={status.failure} /></> : null}
          {leaveButtons(from)}
        </div>
      ) : null}
      {step === "configured" && status?.configured ? (
        <div className={styles.progress} data-remote-configured>
          <code className={styles.address} data-remote-address>{status.configured}</code>
          <p className={styles.note} data-remote-configured-agents={configuredAgentsAt}>
            {configuredAgentsAt === "here" ? t("serverConsole:remoteChoice.configuredBodyAgentsHere", { origin: configuredAgents?.origin })
              : t(configuredAgentsAt === "none" ? "serverConsole:remoteChoice.configuredBodyNoAgents" : "serverConsole:remoteChoice.configuredBody")}</p>
          <button type="button" className={styles.openButton} onClick={close}>{t("serverConsole:remoteChoice.finish")}</button>
          <button type="button" className={styles.laterLink} data-remote-configured-other
            onClick={() => (reach === undefined ? setStep("checking") : afterCheck(reach))}>
            {t("serverConsole:remoteChoice.configuredOther")}</button>
        </div>
      ) : null}
      {step === "done" && doneAddress ? (
        <div className={styles.progress} data-remote-done>
          <code className={styles.address} data-remote-address>{doneAddress}</code>
          {(status?.mode === "address" || status?.mode === "token") && status.addressCheck ? (
            <p className={styles.note} data-remote-address-check={status.addressCheck.problem || "ok"}>
              {status.addressCheck.problem ? t(`serverConsole:remoteChoice.check.${status.addressCheck.problem}`, { context: serverComputerContext() })
                : t("serverConsole:remoteChoice.check.ok", { names: listed(status.addressCheck.names ?? []),
                  date: status.addressCheck.notAfter ? displayDateTime(status.addressCheck.notAfter) : "" })}
            </p>
          ) : null}
          <AddressLiveNote known={status?.liveConnections} ready={!addressBroken} className={styles.liveNote} onRead={readAgain} />
          {addressPicture ? (
            <figure className={styles.qr}>
              <img src={addressPicture} alt={t("serverConsole:remoteChoice.addressQRAlt")} width={112} height={112} />
              <figcaption>{t("serverConsole:remoteChoice.addressQR")}</figcaption>
            </figure>
          ) : null}
          <QuickAddressNote address={doneAddress} className={styles.note} block />
          <button type="button" className={styles.openButton} onClick={close}>{t("serverConsole:remoteChoice.finish")}</button>
          {/* Not this server answering there: back to the address and its tunnel's token, kept as saved meanwhile. */}
          {addressBroken ? <button type="button" className={styles.laterLink} data-remote-done-back
            onClick={() => { leftAddress.current = doneAddress; setDomain((typed) => typed || doneAddress); setStep("domain"); }}>
            {t("common:actions.back")}</button> : null}
          {/* How a Tailscale address is named is for whoever wants it, folded. */}
          {status?.mode === "tailscale" ? (
            <details className={styles.more} data-remote-more>
              <summary>{t("serverConsole:remoteChoice.details")}</summary>
              <p className={styles.note}>{t("serverConsole:tunnel.tailscaleTailnetName")}</p>
            </details>
          ) : null}
        </div>
      ) : null}
      {error ? <p id="remote-address-error" className={styles.error} role="alert">{error}</p> : null}
    </>
  );
  // Escape on the first run's step closes it as it closes the dialog, with the address that came up.
  if (screen) return <FirstRunScreen step="address" name={title} view={step} onLater={close}><div className={styles.screenBody} data-remote-address-choice={step}>{body}</div></FirstRunScreen>;
  const dialog = (
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-remote-address-choice={step}>
      <Backdrop className={styles.backdrop} onClick={close} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <button type="button" className={styles.close} onClick={close} aria-label={t("common:actions.close")}>
          <X size="regular" aria-hidden="true" />
        </button>
        <div ref={bodyRef} className={styles.dialogBody}>{body}</div>
      </section>
    </div>
  );

  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
