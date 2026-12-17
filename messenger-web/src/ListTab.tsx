// A list where it is shown: in a conversation's tab or as a page of its own,
// its code coming as a list is first opened.
import { lazy, Suspense } from "react";

import type { ListProps } from "./list/ListPane";
import { ScreenBoundary } from "./ScreenBoundary";

const ListPane = lazy(() => import("./list/ListPane"));

export function ListTab(props: ListProps) {
  return (
    <ScreenBoundary key={props.id} t={props.t}>
      <Suspense fallback={<div className="m-older" aria-busy="true" />}>
        <ListPane {...props} />
      </Suspense>
    </ScreenBoundary>
  );
}
