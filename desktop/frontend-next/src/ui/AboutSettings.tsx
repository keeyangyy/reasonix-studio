import { t } from "../i18n";
import type { AgentPort } from "../port/port";
import { Group } from "./Group";
import { Logs } from "./Logs";
import { SectionCard } from "./SectionCard";
import { TraceExport } from "./TraceExport";
import { Versions } from "./Versions";

interface Props {
  port: AgentPort;
  homePort: AgentPort;
}

export function AboutSettings({ port, homePort }: Props) {
  return (
    <SectionCard title={t("settings.version_and_diagnostics")}>
      <Group id="versions" title={t("common.version")} hint={t("settings.versions_hint")}>
        <Versions port={homePort} />
      </Group>
      <Group id="logs" title={t("about.logs_and_abnormal_exit_records")} hint={t("settings.logs_hint")}>
        <Logs port={homePort} />
      </Group>
      <TraceExport port={port} />
    </SectionCard>
  );
}
