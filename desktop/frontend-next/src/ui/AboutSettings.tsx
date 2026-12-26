import { useState } from "react";
import { t } from "../i18n";
import { reason } from "../i18n/kernel";
import type { AgentPort } from "../port/port";
import { Group } from "./Group";
import { Logs } from "./Logs";
import { PillButton } from "./SettingRow";
import { SectionCard } from "./SectionCard";
import { TraceExport } from "./TraceExport";
import { Versions } from "./Versions";

interface Props {
  port: AgentPort;
  homePort: AgentPort;
  onFeedback?: () => void | Promise<void>;
}

export function AboutSettings({ port, homePort, onFeedback }: Props) {
  const [feedbackError, setFeedbackError] = useState("");
  const openFeedback = () => {
    if (!onFeedback) return;
    setFeedbackError("");
    void Promise.resolve(onFeedback()).catch((e: unknown) => setFeedbackError(reason(e)));
  };
  return (
    <SectionCard title={t("settings.version_and_diagnostics")}>
      <Group id="versions" title={t("common.version")} hint={t("settings.versions_hint")}>
        <Versions port={homePort} />
      </Group>
      <Group id="logs" title={t("about.logs_and_abnormal_exit_records")} hint={t("settings.logs_hint")}>
        <Logs port={homePort} />
      </Group>
      {onFeedback && (
        <Group id="feedback" title={t("common.send_feedback")}>
          <PillButton action="feedback.open" onClick={openFeedback}>{t("common.send_feedback")}</PillButton>
          {feedbackError && <p className="hint" role="alert">{feedbackError}</p>}
        </Group>
      )}
      <TraceExport port={port} />
    </SectionCard>
  );
}
