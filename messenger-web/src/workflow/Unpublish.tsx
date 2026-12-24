// Asks before a workflow is taken back from being published, and says it was.
import { act, sayDone } from "../act";
import { Confirm } from "../Confirm";
import { broadcast } from "../liveBus";
import type { Words } from "../words";

export function Unpublish(props: { t: Words; workflow: { id: string; title: string }; onClose: () => void; onDone?: () => void }) {
  const { t, workflow } = props;
  const go = async () => {
    props.onClose();
    if (!(await act("workflows.unpublish", { workflow_id: workflow.id }))) return;
    sayDone(t("wfUnpublishedNow"));
    broadcast({ type: "workflows_changed" });
    props.onDone?.();
  };
  return <Confirm t={t} title={t("wfUnpublishConfirm", { name: workflow.title })} help={t("wfUnpublishHelp")} yes={t("wfUnpublish")} danger onClose={props.onClose} onYes={() => void go()} />;
}
