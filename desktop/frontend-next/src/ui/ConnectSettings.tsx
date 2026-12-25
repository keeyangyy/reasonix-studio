import { t } from "../i18n";
import type { HubPort } from "../port/hub";
import type { AgentPort } from "../port/port";
import { Group } from "./Group";
import { Network } from "./Network";
import { PhoneAccess } from "./PhoneAccess";
import { Remotes } from "./Remotes";
import { SectionCard } from "./SectionCard";

interface Props {
  networkPort: AgentPort;
  host: string;
  hub: HubPort;
  onError: (e: unknown) => void;
  remote: boolean;
}

export function ConnectSettings({ networkPort, host, hub, onError, remote }: Props) {
  return (
    <>
      <SectionCard title={t("common.network")}>
        <Group id="network" title={t("common.network")} hint={t("settings.network_hint")}>
          <Network port={networkPort} host={host} />
        </Group>
      </SectionCard>
      {remote && (
        <SectionCard title={t("settings.other_machines")}>
          <Group id="remote" title={t("settings.remote")} hint={t("settings.remote_hint")}>
            <Remotes hub={hub} onError={onError} />
          </Group>
          <Group id="phone" title={t("remote.phone_access")} hint={t("settings.phone_hint")}>
            <PhoneAccess hub={hub} onError={onError} />
          </Group>
        </SectionCard>
      )}
    </>
  );
}
