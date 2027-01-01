// The handlers a row and its grouped work share: Transcript builds them once
// and passes them down, so a row and the activity group draw the same cards
// with the same callbacks.
import type { ExtensionSurface } from "../port/wire";
import type { Props } from "./Transcript";

export interface RowHandlers {
  onBring?: (id: string) => void;
  owed: Set<string>;
  echoes: Set<string>;
  port: Props["port"];
  onApprove: Props["onApprove"];
  onFullAccess: Props["onFullAccess"];
  onPlan: Props["onPlan"];
  onAnswer: Props["onAnswer"];
  onForget: Props["onForget"];
  onSettings: Props["onSettings"];
  onExtInvoke: Props["onExtInvoke"];
  takeovers: Record<string, ExtensionSurface>;
  onExtSubmit: Props["onExtSubmit"];
  onPrepareRewind: Props["onPrepareRewind"];
  onCommitRewind: Props["onCommitRewind"];
  onPrepareFileRevert: Props["onPrepareFileRevert"];
  reply: Props["reply"];
  onResend: Props["onResend"];
  onWithdraw: Props["onWithdraw"];
  onCommitFileRevert: Props["onCommitFileRevert"];
}
