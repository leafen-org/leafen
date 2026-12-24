// Leafen's icons for work and how it stands — a pull request's states, a
// branch, a terminal, an agent waiting or done — part of the services' one
// set (icons.tsx), drawn by its rule.
import { CircleNotch, GitBranch, GitMerge, GitPullRequest, IconBase, Lifebuoy, TerminalWindow, TreeStructure, WarningCircle, type Icon } from "@phosphor-icons/react";
import { forwardRef } from "react";

import { draw, drawnOver, type LeafenIcon } from "./iconRule";

// Nothing of Phosphor's under the lines, for a mark all of whose lines are drawn here.
const nothing = new Map((["thin", "light", "regular", "bold", "fill", "duotone"] as const).map((weight) => [weight, <></>] as const));
const Blank: Icon = forwardRef<SVGSVGElement, Parameters<Icon>[0]>((props, ref) => <IconBase ref={ref} {...props} weights={nothing} />);
Blank.displayName = "Blank";

// A pull request's left side, its two ends and the line between them, and its other end, as Phosphor draws them.
const LEFT = "M96 64a24 24 0 1 1-48 0 24 24 0 0 1 48 0ZM72 88v80M96 192a24 24 0 1 1-48 0 24 24 0 0 1 48 0Z";
const END = "M224 192a24 24 0 1 1-48 0 24 24 0 0 1 48 0Z";

/** A branch of a repository. */
export const BranchIcon: LeafenIcon = (props) => draw(GitBranch, "branch", props);
/** A pull request, open. */
export const PullRequestIcon: LeafenIcon = (props) => draw(GitPullRequest, "pull-request", props);
/** A pull request merged. */
export const MergedIcon: LeafenIcon = (props) => draw(GitMerge, "merged", props);
/** A pull request that is still a draft: its other side in dashes. */
export const DraftPullRequestIcon: LeafenIcon = (props) => drawnOver(Blank, "draft-pull-request", `${LEFT}${END}M200 168v-20M200 116v-20M200 64v-16`, props);
/** A pull request closed, not merged. */
export const ClosedPullRequestIcon: LeafenIcon = (props) => drawnOver(Blank, "closed-pull-request", `${LEFT}${END}M200 168v-40M176 48l48 48M224 48l-48 48`, props);
/** Nothing going on: a small ring. */
export const IdleIcon: LeafenIcon = (props) => drawnOver(Blank, "idle", "M176 128a48 48 0 1 1-96 0 48 48 0 0 1 96 0Z", props);
/** Being worked on: a ring open at its top, turned by where it stands. */
export const WorkingIcon: LeafenIcon = (props) => draw(CircleNotch, "working", props);
/** Someone is wanted: an exclamation in a circle. */
export const AttentionIcon: LeafenIcon = (props) => draw(WarningCircle, "attention", props);
/** Back to where a channel was made from: an arrow to a hash. */
export const ToChannelIcon: LeafenIcon = (props) => drawnOver(Blank, "to-channel", "M20 128h68M64 104l24 24-24 24M132 96h104M124 160h104M172 56l-16 144M220 56l-16 144", props);
export const TerminalIcon: LeafenIcon = (props) => draw(TerminalWindow, "terminal", props);
/** Things under one another, as a tree. */
export const HierarchyIcon: LeafenIcon = (props) => draw(TreeStructure, "hierarchy", props);
/** A stamp: an approval, initials put on a page. */
export const StampIcon: LeafenIcon = (props) => drawnOver(Blank, "stamp",
  "M38.4 217.6h179.2M51.2 179.2v-32h153.6v32ZM108.8 147.2 97.3 79.4a32 32 0 1 1 61.4 0l-11.5 67.8", props);
/** Help at hand, a lifebuoy. */
export const LifebuoyIcon: LeafenIcon = (props) => draw(Lifebuoy, "lifebuoy", props);
