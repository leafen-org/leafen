import { Fragment, type ReactNode } from "react";
import { listed } from "@/lib/sentenceGap";
import { seen } from "../../../../shared-web/src/askedWords";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import own from "./PlatformAppReview.module.css";

/** A name longer than this is cut: the longest a manifest takes is 60 letters, an address may be anything. */
const LONGEST = 160;

/**
 * A name in one of Leafen's lines that is someone else's to choose — an
 * action's, an address, an app's: set apart from the words around it, on one
 * line, with nothing in it that isn't seen, so none reads as Leafen's.
 */
export function Named({ children }: { children: string }) {
  const name = seen(children);
  return <bdi className={own.name}>{name.length > LONGEST ? `${name.slice(0, LONGEST)}…` : name}</bdi>;
}

/** Nodes one after another, by the comma the screen's language parts things with. */
export function listedNodes(nodes: readonly ReactNode[]): ReactNode {
  const comma = listed(["x", "x"]).replace(/[\u200e\u200f\u2066-\u2069]/gu, "").slice(1, -1);
  return nodes.map((node, at) => <Fragment key={at}>{at ? comma : null}{node}</Fragment>);
}

/** A sentence of Leafen's with nodes, one after another, at the one place `say` fills. */
export const sentenceWith = (say: (at: string) => string, nodes: readonly ReactNode[]): ReactNode =>
  sentencePlaces({ at: listedNodes(nodes) }, ({ at }) => say(at));
