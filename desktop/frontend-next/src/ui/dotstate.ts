// What one conversation's dot says, shared by pane tabs and session rows.
// One state per conversation, fixed priority: waiting > running > unread >
// recent > read.
export type DotState = "waiting" | "running" | "unread" | "recent" | "read";

export interface DotInputs {
  /** A person's decision or a folder trust is needed: the session is stuck on you. */
  waiting?: boolean;
  running?: boolean;
  /** Server-side unread (FinishedAt after ViewedAt). */
  unread?: boolean;
  /** Read, but still within the running list's grace window. */
  recent?: boolean;
}

export function dotState(f: DotInputs): DotState {
  if (f.waiting) return "waiting";
  if (f.running) return "running";
  if (f.unread) return "unread";
  if (f.recent) return "recent";
  return "read";
}
