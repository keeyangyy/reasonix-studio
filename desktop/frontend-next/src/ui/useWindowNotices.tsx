import { useMemo, type Dispatch, type ReactNode, type SetStateAction } from "react";
import type { TreeWorkspace } from "../port/hub";
import { AutoArchiveNotice } from "./AutoArchiveNotice";
import { ErrorBar } from "./ErrorBar";

/** What the window says about itself. A refused action's reason is the error bar
 *  and takes the place of the passing notes, which fill it when there is none. */
export function useWindowNotices({ error, setError, tree }: {
  error: string;
  setError: Dispatch<SetStateAction<string>>;
  tree: TreeWorkspace[];
}): { errorBar: ReactNode; note: ReactNode; bar: ReactNode } {
  const errorBar = useMemo(() => (error ? <ErrorBar text={error} onDismiss={() => setError("")} /> : null), [error, setError]);
  const note = useMemo(() => <AutoArchiveNotice tree={tree} />, [tree]);
  return { errorBar, note, bar: errorBar ?? note };
}
