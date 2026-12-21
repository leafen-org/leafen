// The organizations of other servers the workspace works with, as Slack's
// connections page (its admin site's "Connections"): each with whether it is
// connected and how many channels are shared with it, and, at its ⋯,
// disconnecting it — from every channel and direct message at once, asked
// first, as it can't be undone. Leafen's own: a connection that goes nowhere
// for an address read on the way says it has stopped, and why — this
// server's, said once above the list with the one press to an https
// address of Leafen's own, or the other's, on its row.
import { useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { broadcast } from "../liveBus";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { whyWords } from "../FailedLine";
import { ReadEnd } from "../ReadEnd";
import { ShareWhy } from "../ShareWhy";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

type Organization = {
  team_id: string;
  team_name: string;
  public_channel_count: number;
  private_channel_count: number;
  connection_status: "CONNECTED" | "DISCONNECTED" | "IN_REVIEW";
  last_active_timestamp: number;
  // Why it goes nowhere now, where it doesn't (plain_address, peer_plain_address).
  stopped?: string;
};

const STATUS: Record<Organization["connection_status"], Word> = { CONNECTED: "connConnected", DISCONNECTED: "connDisconnected", IN_REVIEW: "connInReview" };

export default function Connections(props: AdminShared) {
  const { t } = props;
  const [menu, setMenu] = useState("");
  const [cutting, setCutting] = useState<Organization | null>(null);
  // This server's own reason none of its connections goes anywhere now.
  const [stopped, setStopped] = useState("");
  const read = useRead<Organization>("connections", async () => {
    const answer = await callMethod("team.externalTeams.list");
    if (answer.ok) setStopped(typeof answer.stopped === "string" ? answer.stopped : "");
    return answer.ok ? { items: list<Organization>(answer, "organizations") ?? [], next: "" } : { why: answer.error };
  });
  const day = (at: number) => (at ? new Intl.DateTimeFormat(props.language, { dateStyle: "medium" }).format(new Date(at * 1000)) : "");
  // The server decides: the row changes once it said it was done.
  const disconnect = async (one: Organization) => {
    setCutting(null);
    const answer = await callMethod("team.externalTeams.disconnect", { target_team: one.team_id });
    if (!answer.ok) return sayWhy(answer.error);
    props.say(t("connDisconnectedSaid", { name: one.team_name }));
    read.reload();
  };
  return (
    <>
      <AdminHead title={t("connTitle")} />
      {stopped && <ShareWhy t={t} why={stopped} />}
      <div className="m-admin-table">
        {read.items.length > 0 && (
          <table>
            <thead><tr><th>{t("connOrganization")}</th><th /><th>{t("connStatus")}</th><th>{t("connChannels")}</th><th>{t("connSince")}</th></tr></thead>
            <tbody>
              {read.items.map((one) => (
                <tr key={one.team_id} className={one.connection_status === "DISCONNECTED" ? "m-admin-gone" : undefined}>
                  <td>{one.team_name}</td>
                  <td>
                    <span className="m-menu-holder">
                      {one.connection_status !== "DISCONNECTED" && (
                        <button type="button" className="m-icon-button" aria-label={t("connActionsFor", { name: one.team_name })} aria-haspopup="menu"
                          aria-expanded={menu === one.team_id} onClick={() => setMenu(one.team_id)}><I.Dots size={16} /></button>
                      )}
                      {menu === one.team_id && (
                        <Under label={t("connActionsFor", { name: one.team_name })} onClose={() => setMenu("")}>
                          <button type="button" role="menuitem" className="m-danger" onClick={() => (setMenu(""), setCutting(one))}>
                            {t("connDisconnectOne", { name: one.team_name })}
                          </button>
                        </Under>
                      )}
                    </span>
                  </td>
                  <td>
                    {one.stopped ? t("connStopped") : t(STATUS[one.connection_status] ?? "connConnected")}
                    {one.stopped === "peer_plain_address" && <small className="m-conn-why">{whyWords(t, one.stopped)}</small>}
                  </td>
                  <td>{one.public_channel_count + one.private_channel_count}</td>
                  <td>{day(one.last_active_timestamp)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <ReadEnd t={t} read={read} words={t("connectionsFailed")} />
        {read.known && read.items.length === 0 && (
          <div className="m-empty m-admin-empty">
            <p>{t("connNone")}</p>
            {/* As Slack's: making a channel to share, its add people window taking other organizations' people. */}
            <button type="button" className="m-plain m-small" onClick={() => broadcast({ type: "new_channel" })}>{t("connShareChannel")}</button>
          </div>
        )}
      </div>
      {cutting && (
        <Confirm t={t} danger title={t("connDisconnectAsk", { name: cutting.team_name })} help={t("connDisconnectHelp")} yes={t("connDisconnect")}
          onClose={() => setCutting(null)} onYes={() => void disconnect(cutting)} />
      )}
    </>
  );
}
