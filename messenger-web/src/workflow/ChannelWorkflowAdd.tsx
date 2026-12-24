// The windows putting a workflow in one of a channel's lists: "워크플로 추가"
// bookmarks one in its Workflows tab, "워크플로 추천" features one in its
// message box — of those not in it yet (WorkflowPick.tsx).
import type { Words } from "../words";
import { changeList, useChannelList, type ChannelList } from "./channelLists";
import { WorkflowPick } from "./WorkflowPick";

// Each list's window: its title, and the word of the button that puts one in.
const WORDS = { bookmarked: ["wfAddTitle", "add"], featured: ["wfFeatureTitle", "wfFeatureYes"] } as const;

export function ChannelWorkflowAdd(props: { t: Words; channel: string; list?: ChannelList; onClose: () => void }) {
  const list = props.list ?? "bookmarked";
  const [title, yes] = WORDS[list];
  const there = useChannelList(list, props.channel).items.map((one) => one.workflow_id);
  return (
    // Closed at once, the line in its list; refused, it goes again.
    <WorkflowPick t={props.t} title={title} yes={yes} except={there} onClose={props.onClose}
      onPick={(one) => void changeList(list, props.channel, "add", { id: one.link.split("/").at(-1)!, title: one.title, workflow_id: one.id, description: one.description, trigger: "link" })} />
  );
}
