import { Fragment, useState } from "react";
import { t } from "../i18n";
import {
  FOLD_CHOICES,
  FOLD_DEFAULTS,
  FOLD_SCOPE_CHOICES,
  SHORT_REPLY_WIDTH_MAX,
  SHORT_REPLY_WIDTH_MIN,
  SHORT_REPLY_WIDTH_STEP,
  setFoldModes,
  setFoldScope,
  setShortReplyWidth,
  setShowsThinkingPreview,
  type Fold,
  type FoldMode,
  type FoldModes,
  type FoldScope,
} from "../state/prefs";
import { startsOpen, useFoldModes, useFoldScope, useShortReplyWidth, useThinkingPreview } from "../state/foldpref";
import { ApplyNote } from "./Group";
import { Switch } from "./Switch";
import { displayWidth } from "./turnrows";

const PARTS: [Fold, string, string][] = [
  ["thinking", "chat.thinking_2", "chat.the_models_reasoning_before_it"],
  ["activity", "chat.activity", "chat.a_run_of_tool_calls"],
  ["steps", "chat.step_details", "chat.each_steps_arguments_output_and"],
  ["output", "chat.long_output", "chat.command_output_and_file_contents"],
  ["compaction", "chat.compaction_brief", "chat.the_brief_the_model_works"],
];

const MODE: Record<FoldMode, string> = {
  folded: "common.collapse",
  live: "chat.open_while_running",
  turn: "chat.open_this_turn",
  failed: "chat.open_on_failure",
  changed: "chat.open_on_file_change",
  open: "common.expand",
};

// The intermediate-step row says 折叠 for its folded mode, as the owner named it.
const MIDSTEPS_MODE: Partial<Record<FoldMode, string>> = { folded: "chat.midsteps_folded" };

// Long output is clipped rather than folded, so its two answers say so.
const OUTPUT_MODE: Partial<Record<FoldMode, string>> = { folded: "chat.clipped", open: "look.full" };

const SCOPE_LABEL: Record<FoldScope, string> = {
  steps: "chat.fold_scope_steps",
  short: "chat.fold_scope_short",
  all: "chat.fold_scope_all",
};

const SCOPE_DESC: Record<FoldScope, string> = {
  steps: "chat.fold_scope_steps_desc",
  short: "chat.fold_scope_short_desc",
  all: "chat.fold_scope_all_desc",
};

interface Preset {
  id: string;
  name: string;
  scope: FoldScope;
  modes: FoldModes;
}

const PRESETS: Preset[] = [
  {
    id: "compact", name: "chat.compact", scope: "all",
    modes: { midsteps: "folded", thinking: "folded", activity: "folded", steps: "folded", output: "folded", compaction: "folded" },
  },
  { id: "standard", name: "look.standard", scope: "short", modes: FOLD_DEFAULTS },
  {
    id: "changes", name: "chat.changes_only", scope: "steps",
    modes: { midsteps: "turn", thinking: "folded", activity: "changed", steps: "changed", output: "folded", compaction: "folded" },
  },
  {
    id: "full", name: "chat.detailed", scope: "steps",
    modes: { midsteps: "open", thinking: "open", activity: "open", steps: "open", output: "open", compaction: "open" },
  },
];

const sameModes = (a: FoldModes, b: FoldModes) => (Object.keys(FOLD_CHOICES) as Fold[]).every((k) => a[k] === b[k]);

/** How each foldable part of a conversation starts on this machine. A block the
 *  reader has already opened or closed keeps that choice. */
export function Folding() {
  const modes = useFoldModes();
  const scope = useFoldScope();
  const shortWidth = useShortReplyWidth();
  const thinkingPreview = useThinkingPreview();
  const [hot, setHot] = useState<Fold | null>(null);
  const [live, setLive] = useState(false);
  const preset = PRESETS.find((p) => p.scope === scope && sameModes(p.modes, modes))?.id;

  return (
    <section className="grp" id="set-folding" data-setting="folding">
      <p className="hint">{t("chat.whether_each_part_of_a")}</p>
      <div className="grp-hd">
        <h4>{t("chat.folding_preset")}</h4>
        {!preset && <span className="now">{t("common.custom")}</span>}
      </div>
      <div className="seg" data-text role="radiogroup" aria-label={t("chat.folding_preset")}>
        {PRESETS.map((p) => (
          <button key={p.id} role="radio" data-action="transcript.fold-preset" data-value={p.id} aria-checked={preset === p.id}
            onClick={() => { setFoldModes(p.modes); setFoldScope(p.scope); }}>
            {t(p.name)}
          </button>
        ))}
      </div>

      <FoldPreview modes={modes} scope={scope} shortWidth={shortWidth} thinkingPreview={thinkingPreview} hot={hot} live={live} onLive={setLive} />

      <div className="fold-group" id="set-fold-work" data-setting="fold-work">
        <div className="grp-hd"><h4>{t("chat.midsteps")}</h4></div>
        <p className="hint">{t("chat.process_folding_hint")}</p>
        <div className="fold-rows">
          <div className="fold-row">
            <span className="tx">
              <span className="lb">{t("chat.fold_scope")}</span>
              <span className="ds">{t(SCOPE_DESC[scope])}</span>
            </span>
            <div className="seg" data-text role="radiogroup" aria-label={t("chat.fold_scope")}>
              {FOLD_SCOPE_CHOICES.map((s) => (
                <button key={s} role="radio" data-action="transcript.fold-scope" data-value={s} aria-checked={scope === s}
                  onClick={() => setFoldScope(s)}>
                  {t(SCOPE_LABEL[s])}
                </button>
              ))}
            </div>
          </div>
          {scope === "short" && (
            <div className="fold-row">
              <span className="tx">
                <span className="lb">{t("chat.short_reply_width")}</span>
                <span className="ds">{t("chat.short_reply_width_note", { n: Math.round(shortWidth / 2) })}</span>
              </span>
              <span className="fold-range">
                <input
                  type="range"
                  aria-label={t("chat.short_reply_width")}
                  min={SHORT_REPLY_WIDTH_MIN}
                  max={SHORT_REPLY_WIDTH_MAX}
                  step={SHORT_REPLY_WIDTH_STEP}
                  value={shortWidth}
                  data-action-change="transcript.fold-width"
                  onChange={(e) => setShortReplyWidth(Number(e.target.value))}
                />
                <b className="val">{t("chat.short_reply_width_value", { n: shortWidth })}</b>
              </span>
            </div>
          )}
          <div className="fold-row">
            <span className="tx">
              <span className="lb">{t("chat.fold_timing")}</span>
              <span className="ds">{t("chat.fold_timing_desc")}</span>
            </span>
            <div className="seg" data-text role="radiogroup" aria-label={t("chat.fold_timing")}>
              {FOLD_CHOICES.midsteps.map((mode) => (
                <button key={mode} role="radio" data-action="transcript.fold" data-value={`midsteps:${mode}`} aria-checked={modes.midsteps === mode}
                  onClick={() => setFoldModes({ midsteps: mode })}>
                  {t(MIDSTEPS_MODE[mode] || MODE[mode])}
                </button>
              ))}
            </div>
          </div>
        </div>
      </div>

      <div className="grp-hd"><h4>{t("chat.other_folds")}</h4></div>
      <div className="grp-items fold-rows" onMouseLeave={() => setHot(null)}>
        {PARTS.map(([kind, label, why]) => (
          <Fragment key={kind}>
            <div className="fold-row" data-hot={hot === kind ? "" : undefined}
              onMouseEnter={() => setHot(kind)} onFocus={() => setHot(kind)}>
              <span className="tx">
                <span className="lb">{t(label)}</span>
                <span className="ds">{t(why)}</span>
              </span>
              <div className="seg" data-text role="radiogroup" aria-label={t(label)}>
                {FOLD_CHOICES[kind].map((mode) => (
                  <button key={mode} role="radio" data-action="transcript.fold" data-value={`${kind}:${mode}`}
                    aria-checked={modes[kind] === mode} onClick={() => setFoldModes({ [kind]: mode })}>
                    {t((kind === "output" && OUTPUT_MODE[mode]) || MODE[mode])}
                  </button>
                ))}
              </div>
            </div>
            {kind === "thinking" && (
              <div className="lrow" onMouseEnter={() => setHot(kind)} onFocus={() => setHot(kind)}>
                <span className="tx">
                  <span className="lb">{t("chat.preview_the_beginning_when_collapsed")}</span>
                  <span className="ds">{t("chat.show_one_line_of_opening")}</span>
                </span>
                <Switch data-action="transcript.thinking-preview" on={thinkingPreview} label={t("chat.preview_the_beginning_when_collapsed")}
                  onClick={() => setShowsThinkingPreview(!thinkingPreview)} />
              </div>
            )}
          </Fragment>
        ))}
      </div>
      <ApplyNote id="folding" />
    </section>
  );
}

// A schematic turn rather than real cards: it has to show a failed step and a
// running one on demand, which no real conversation holds still for.
function FoldPreview({ modes, scope, shortWidth, thinkingPreview, hot, live, onLive }: {
  modes: FoldModes; scope: FoldScope; shortWidth: number; thinkingPreview: boolean; hot: Fold | null; live: boolean; onLive: (v: boolean) => void;
}) {
  const think = startsOpen(modes.thinking, live);
  const work = startsOpen(modes.activity, live, false, true);
  const step = (failed: boolean, changed = false) => startsOpen(modes.steps, false, failed, changed);
  const part = (kind: Fold) => ({ "data-part": kind, "data-hot": hot === kind ? "" : undefined });
  // Representative intermediate replies: the scope and the width decide which of
  // them join the process block (and the summary counts them as words).
  const replies = [
    { id: "short", text: t("chat.fold_preview_reply_short") },
    { id: "long", text: t("chat.fold_preview_reply_long") },
  ];
  const joins = (text: string) => scope === "all" || (scope === "short" && displayWidth(text) <= shortWidth);
  const inProcess = replies.filter((r) => joins(r.text));
  const outside = replies.filter((r) => !joins(r.text));
  return (
    <figure className="fold-prev" aria-hidden="true">
      <figcaption>
        <span>{t("common.preview")}</span>
        <div className="seg" data-text role="group">
          <button tabIndex={-1} data-action="transcript.fold-preview" data-value="live" aria-pressed={live} onClick={() => onLive(true)}>{t("common.running")}</button>
          <button tabIndex={-1} data-action="transcript.fold-preview" data-value="done" aria-pressed={!live} onClick={() => onLive(false)}>{t("common.done_2")}</button>
        </div>
      </figcaption>
      <div className="fp-turn">
        <div className="fp-who">reasonix</div>
        <div className="fp-block" {...part("thinking")} data-open={think ? "" : undefined}>
          <span className="fp-sum">{live ? t("chat.thinking") : t("chat.thought_for_6s")}</span>
          {think && <Lines n={2} dim />}
          {!think && thinkingPreview && <span className="thinking-preview">{t("chat.check_the_configuration_first_then")}</span>}
        </div>
        {!live && <Lines n={2} />}
        <div className="fp-block fp-work" {...part("activity")} data-open={work ? "" : undefined}>
          <span className="fp-sum">
            {t("chat.activity")}
            <i>{live ? t("common.running") : t("chat.n_3_actions_1_failed")}</i>
          </span>
          {work && (
            <div className="fp-steps">
              {inProcess.map((r) => <span key={r.id} className="fp-reply" data-reply={r.id}>{r.text}</span>)}
              <Step name="read_file" arg="src/app.ts" open={step(false)} hot={hot} />
              <Step name="edit_file" arg="src/app.ts" open={step(false, true)} hot={hot} />
              <Step name="bash" arg="npm test" open={step(!live)} failed={!live} long hot={hot} output={modes.output === "open"} />
            </div>
          )}
        </div>
        {outside.map((r) => <div key={r.id} className="fp-block fp-reply" data-reply={r.id}>{r.text}</div>)}
        <div className="fp-block" {...part("compaction")} data-open={startsOpen(modes.compaction) ? "" : undefined}>
          <span className="fp-sum">{t("chat.see_the_digest_it_carries")}</span>
          {startsOpen(modes.compaction) && <Lines n={2} dim />}
        </div>
      </div>
    </figure>
  );
}

function Step({ name, arg, open, failed, long, output, hot }: {
  name: string; arg: string; open: boolean; failed?: boolean; long?: boolean; output?: boolean; hot: Fold | null;
}) {
  return (
    <div className="fp-block fp-step" data-part="steps" data-hot={hot === "steps" ? "" : undefined}
      data-open={open ? "" : undefined} data-failed={failed ? "" : undefined}>
      <span className="fp-sum"><b>{name}</b> {arg}</span>
      {open && (
        <div className="fp-out" data-part="output" data-hot={hot === "output" ? "" : undefined} data-clip={long && !output ? "" : undefined}>
          <Lines n={long ? (output ? 6 : 3) : 1} mono />
          {long && <span className="fp-more">{output ? t("common.collapse") : t("chat.show_all")}</span>}
        </div>
      )}
    </div>
  );
}

function Lines({ n, dim, mono }: { n: number; dim?: boolean; mono?: boolean }) {
  return (
    <span className="fp-lines" data-dim={dim ? "" : undefined} data-mono={mono ? "" : undefined}>
      {Array.from({ length: n }, (_, i) => <span key={i} style={{ width: `${[92, 74, 86, 60, 80, 48][i % 6]}%` }} />)}
    </span>
  );
}
