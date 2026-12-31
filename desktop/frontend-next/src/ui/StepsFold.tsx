import { useRef, type Dispatch, type ReactNode, type SetStateAction } from "react";
import { t } from "../i18n";
import { startsOpenSteps, useFoldModes } from "../state/foldpref";
import type { Item } from "../state/session";
import { toolFailed } from "./cards/outcome";
import { Now } from "./ActivityHead";
import { StudioIcon } from "./StudioIcon";
import { stepStats, type Row, type StepsRow } from "./turnrows";

type ToolItem = Extract<Item, { t: "tool" }>;

function runningStepTool(steps: readonly Row[]): ToolItem | undefined {
  for (let i = steps.length - 1; i >= 0; i--) {
    const activity = steps[i].activity ?? [];
    for (let j = activity.length - 1; j >= 0; j--) {
      const item = activity[j];
      if (item.t === "tool" && item.running) return item;
    }
  }
  return undefined;
}

const failureCount = (item: Item) => (item.t === "tool" ? Number(toolFailed(item.tool)) : item.t === "reads" ? item.tools.filter(toolFailed).length : 0);

/** A block of consecutive process rows under one line: what the block did
 *  (operations, thoughts, failures, process notices) and, while it runs folded,
 *  the call still in flight. The body is always rendered, closed or not: find,
 *  copy and the graph's landing reach into it. */
export function StepsFold({ open, onOpen, calls, failures, thoughts, words, notices, warns, now, children }: {
  open: boolean;
  onOpen: (next: boolean) => void;
  calls: number;
  failures: number;
  thoughts: number;
  words: number;
  notices: number;
  warns: number;
  now?: ToolItem;
  children: ReactNode;
}) {
  // A find-in-page or other browser-driven expansion fires `toggle` without a
  // user click; only a summary activation becomes the reader's own choice.
  const picked = useRef(false);
  return (
    <details className="activity-group steps-fold" data-failed={failures ? "" : undefined} data-warn={warns > 0 && failures === 0 ? "" : undefined} open={open} onToggle={(e) => {
      if (!picked.current) return;
      picked.current = false;
      onOpen(e.currentTarget.open);
    }}>
      <summary onClick={() => { picked.current = true; }}>
        <StudioIcon name={failures || warns ? "warning" : "check"} className="activity-status-icon" />
        <span className="activity-title">{t("chat.midsteps")}</span>
        {now && !open && <Now key={now.id} tool={now.tool} startedAt={now.tool.startedAt} />}
        {failures > 0 && <span className="activity-errors">{t("chat.n_failed", { n: failures })}</span>}
        <span className="activity-count">{t("chat.count_actions", { count: calls })}</span>
        {thoughts > 0 && <span className="activity-count">{t("chat.count_thoughts", { count: thoughts })}</span>}
        {words > 0 && <span className="activity-count">{t("chat.notes_count", { count: words })}</span>}
        {notices > 0 && <span className="activity-count">{t("chat.count_notices", { count: notices })}</span>}
        <StudioIcon name="down" className="activity-fold-icon" />
      </summary>
      <div className="activity-body steps-fold-body">{children}</div>
    </details>
  );
}

/** StepsBlock reads the current mode and the manual open state for one steps
 *  row of the transcript and hands everything to StepsFold. */
export function StepsBlock({ row, opened, onOpened, draw }: {
  row: StepsRow;
  opened: Record<string, boolean>;
  onOpened: Dispatch<SetStateAction<Record<string, boolean>>>;
  draw: (rows: Row[]) => ReactNode;
}) {
  const foldModes = useFoldModes();
  const key = `steps:${row.id}`;
  const open = opened[key] ?? startsOpenSteps(foldModes.midsteps, row.live, row.turnLive);
  const stats = stepStats(row.steps, failureCount);
  return (
    <StepsFold open={open} onOpen={(next) => onOpened((all) => (all[key] === next ? all : { ...all, [key]: next }))} {...stats} now={runningStepTool(row.steps)}>
      {draw(row.steps)}
    </StepsFold>
  );
}