// Slack Connect's workflow usage, as its row in Slack's permissions: whether
// people of other organizations run the workspace's workflows, and whether
// its members run theirs — each with whether workflows with connector steps
// of apps made elsewhere are among them, asked under it while it is on.
import type { AdminShared } from "./AdminPage";
import { SettingRow, Tick } from "./SettingRow";

export type WorkflowUsage = {
  slack_connect_workflows_external: boolean;
  slack_connect_workflows_external_connectors: boolean;
  slack_connect_workflows_members: boolean;
  slack_connect_workflows_members_connectors: boolean;
};

export function ConnectWorkflowsRow(o: { t: AdminShared["t"]; permits: WorkflowUsage | null; save: (change: WorkflowUsage) => Promise<boolean> }) {
  const { t } = o;
  const value = o.permits && {
    slack_connect_workflows_external: o.permits.slack_connect_workflows_external,
    slack_connect_workflows_external_connectors: o.permits.slack_connect_workflows_external_connectors,
    slack_connect_workflows_members: o.permits.slack_connect_workflows_members,
    slack_connect_workflows_members_connectors: o.permits.slack_connect_workflows_members_connectors,
  };
  return (
    <SettingRow t={t} title={t("permConnectWorkflows")} help={t("permConnectWorkflowsHelp")} value={value} save={o.save}>
      {(usage, put) => (
        <>
          <Tick label={t("permConnectWorkflowsOutside")} value={usage.slack_connect_workflows_external} set={(on) => put({ ...usage, slack_connect_workflows_external: on })} />
          {usage.slack_connect_workflows_external && (
            <Connectors t={t} label={t("permConnectWorkflowsOutsideConnectors")} value={usage.slack_connect_workflows_external_connectors}
              set={(on) => put({ ...usage, slack_connect_workflows_external_connectors: on })} />
          )}
          <Tick label={t("permConnectWorkflowsMembers")} value={usage.slack_connect_workflows_members} set={(on) => put({ ...usage, slack_connect_workflows_members: on })} />
          {usage.slack_connect_workflows_members && (
            <Connectors t={t} label={t("permConnectWorkflowsMembersConnectors")} value={usage.slack_connect_workflows_members_connectors}
              set={(on) => put({ ...usage, slack_connect_workflows_members_connectors: on })} />
          )}
        </>
      )}
    </SettingRow>
  );
}

/** Workflows with connector steps, in a box under the line they are of. */
function Connectors(o: { t: AdminShared["t"]; label: string; value: boolean; set: (on: boolean) => void }) {
  return (
    <div className="m-setting-boxed">
      <h4>{o.t("permConnectWorkflowsConnectors")}</h4>
      <p className="m-dim m-setting-note">{o.t("permConnectWorkflowsConnectorsHelp")}</p>
      <Tick label={o.label} value={o.value} set={o.set} />
    </div>
  );
}
