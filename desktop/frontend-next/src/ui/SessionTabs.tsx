import { t } from "../i18n";
import type { SessionScope } from "./sessionScope";

// One place for the sidebar's views: the project tree, the global recent list,
// and the three filtered project trees. 「需要你」and「未读」are gone, so the
// whole scope is these five buttons.
const TABS: { value: SessionScope; label: string }[] = [
  { value: "all", label: "common.project" },
  { value: "pinned", label: "session.pinned_2" },
  { value: "live", label: "plan.step.now" },
  { value: "recent", label: "session.recent" },
  { value: "archived", label: "common.archived_2" },
];

export function SessionTabs({ scope, onScope }: { scope: SessionScope; onScope: (next: SessionScope) => void }) {
  return (
    <div className="vtabs session-tabs" role="group" aria-label={t("session.session_view")}>
      {TABS.map((tab) => (
        <button key={tab.value} type="button" className="vtab" data-action="session.filter" data-value={tab.value}
          aria-pressed={scope === tab.value} onClick={() => onScope(tab.value)}>
          {t(tab.label)}
        </button>
      ))}
    </div>
  );
}
