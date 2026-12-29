import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { t } from "../i18n";
import { reason } from "../i18n/kernel";
import type { AgentPort, CompactionSettings } from "../port/port";

const tokens = (n: number) => (n >= 1000 ? `${Math.round(n / 1000)}k` : String(n));

// The settings surface accepts 30%–90% of the window; the kernel refuses the
// same range, so the input's bounds do not need a round trip to be known.
const MIN_PCT = 30;
const MAX_PCT = 90;

// The four presets the settings offer; the second is the recommended one.
const PRESETS: readonly { ratio: number; name: string; effect: string; recommended?: boolean }[] = [
  { ratio: 0.70, name: "chat.ratio_active", effect: "chat.ratio_active_effect" },
  { ratio: 0.80, name: "chat.ratio_recommended", effect: "chat.ratio_recommended_effect", recommended: true },
  { ratio: 0.85, name: "chat.ratio_later", effect: "chat.ratio_later_effect" },
  { ratio: 0.90, name: "chat.ratio_latest", effect: "chat.ratio_latest_effect" },
];

// One decimal shows whole presets cleanly and keeps a custom value readable.
const percentText = (ratio: number) => String(Math.round(ratio * 1000) / 10);

export function Compaction({ port }: { port: AgentPort }) {
  const [box, setBox] = useState<CompactionSettings | null>(null);
  const [used, setUsed] = useState<number | null>(null);
  const [custom, setCustom] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [invalid, setInvalid] = useState(false);
  const customRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    port
      .compaction()
      .then((b) => {
        setBox(b);
        setCustom(percentText(b.ratio));
      })
      .catch(() => setBox(null));
    // The threshold is a number until it is next to the session's own usage,
    // and then it is a distance. A gauge that fails to load costs the reader
    // the distance, not the setting.
    port.context().then((c) => setUsed(c.used)).catch(() => setUsed(null));
  }, [port]);

  if (!box) return <div className="empty">{t("chat.the_compaction_settings_could_not")}</div>;

  const win = box.context_window;
  const capacity = Math.round(win * box.ratio);
  const off = win === 0;
  const pct = off || !used ? 0 : Math.min((used / box.trigger) * 100, 100);
  const preset = PRESETS.find((p) => Math.abs(p.ratio - box.ratio) < 0.0005);

  const save = async (ratio: number) => {
    if (busy) return;
    setBusy(true);
    setError("");
    setInvalid(false);
    try {
      const next = await port.saveCompactionRatio(ratio);
      setBox(next);
      setCustom(percentText(next.ratio));
    } catch (e) {
      setError(reason(e));
    } finally {
      setBusy(false);
    }
  };

  const applyCustom = () => {
    const raw = custom.trim();
    const n = Number(raw);
    if (raw === "" || !Number.isFinite(n) || n < MIN_PCT || n > MAX_PCT) {
      setInvalid(true);
      setError(t("chat.ratio_invalid", { min: MIN_PCT, max: MAX_PCT }));
      return;
    }
    setInvalid(false);
    if (Math.abs(n / 100 - box.ratio) < 0.0005) {
      setError("");
      return;
    }
    void save(n / 100);
  };

  return (
    <>
      <div className="cmp">
        {off ? (
          <p className="note">{t("chat.this_source_declares_no_context")}</p>
        ) : (
          <>
            <div className="cmpg">
              <div className="r">
                <span className="k">{t("common.now")}</span>
                <b>{used === null ? "—" : tokens(used)}</b>
              </div>
              <div className="r">
                <span className="k">{t("chat.next_maintenance")}</span>
                <b>{tokens(box.trigger)}</b>
              </div>
              <div className="r">
                <span className="k">{t("chat.model_window")}</span>
                <b>{tokens(win)}</b>
              </div>
            </div>
            {used !== null && (
              <div className="cmpbar" role="presentation">
                <i style={{ width: `${pct}%` }} />
              </div>
            )}
            <p className="note">{t("chat.this_session_should_tidy_its", { n: tokens(box.trigger) })}</p>
          </>
        )}
      </div>

      <div className="cmp-ratio">
        <div className="cmp-ratio-hd">
          <span className="lb">{t("chat.auto_maintenance_threshold")}</span>
          <span className="ds">{t("chat.auto_maintenance_threshold_desc")}</span>
        </div>
        <div className="cmp-ratio-list" role="radiogroup" aria-label={t("chat.auto_maintenance_threshold")}>
          {PRESETS.map((p) => (
            <label key={p.ratio} className="cmp-ratio-pick" data-selected={preset?.ratio === p.ratio ? "" : undefined}>
              <input
                type="radio"
                name="compact-ratio"
                value={p.ratio}
                checked={preset?.ratio === p.ratio}
                disabled={busy}
                data-action-change="compaction.ratio"
                onChange={() => void save(p.ratio)}
              />
              <span className="nm">{t(p.name)}</span>
              <span className="pct">{Math.round(p.ratio * 100)}%</span>
              <span className="eff">— {t(p.effect)}</span>
              {p.recommended && <span className="cmp-ratio-rec">{t("chat.ratio_recommended_badge")}</span>}
            </label>
          ))}
          <label className="cmp-ratio-pick cmp-ratio-custom" data-selected={!preset ? "" : undefined}>
            <input
              type="radio"
              name="compact-ratio"
              value="custom"
              checked={!preset}
              disabled={busy}
              data-action-change="compaction.ratio"
              onChange={() => customRef.current?.focus()}
            />
            <span className="nm">{t("chat.ratio_custom")}</span>
            <span className="cmp-ratio-inline">
              <input
                ref={customRef}
                type="number"
                inputMode="decimal"
                min={MIN_PCT}
                max={MAX_PCT}
                step={0.1}
                value={custom}
                placeholder={t("chat.ratio_custom_placeholder")}
                aria-label={t("chat.ratio_custom_aria")}
                aria-invalid={invalid ? true : undefined}
                disabled={busy}
                data-action-change="compaction.ratio"
                data-action-keydown="compaction.ratio"
                onChange={(e) => { setCustom(e.target.value); setInvalid(false); setError(""); }}
                onKeyDown={(e: KeyboardEvent<HTMLInputElement>) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    applyCustom();
                  }
                }}
              />
              <span>%</span>
              <button type="button" className="applybtn" data-action="compaction.ratio" disabled={busy} onClick={applyCustom}>
                {t("chat.ratio_apply")}
              </button>
            </span>
          </label>
        </div>
        <p className={error ? "cmp-ratio-msg err" : "cmp-ratio-msg"}>{error || t("chat.ratio_impact")}</p>
      </div>

      <div className="lrow">
        <span className="tx">
          <span className="lb">{t("chat.capacity_guard")}</span>
          <span className="ds">
            {t("chat.compacts_at_p_of_the", { p: String(Math.round(box.ratio * 100)) })}
          </span>
        </span>
        <span className="sc">{off ? "—" : tokens(capacity)}</span>
      </div>
    </>
  );
}
