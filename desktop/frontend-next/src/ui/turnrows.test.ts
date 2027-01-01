import { describe, expect, it } from "vitest";
import type { Item } from "../state/session_types";
import { displayWidth, repeatedSpeakers, sameMembers, stepStats, transcriptRows, type Row, type TranscriptRowsOptions } from "./turnrows";

const me = (id: string, text: string, pending?: boolean): Item => ({ t: "user", id, text, pending });
const said = (id: string, text: string, done = true): Item => ({ t: "say", id, text, done });
const thought = (id: string, reasoning: string, done = true): Item => ({ t: "say", id, text: "", reasoning, done });
const ran = (id: string): Item => ({ t: "tool", id, tool: { id, name: "bash" } as never, running: false, children: [] });
const notice = (id: string, code: string, level = "info"): Item => ({ t: "notice", id, level, code, text: "note" });
const ask = (id: string, answered?: string[][]): Item => ({ t: "ask", id, ask: { id: "a", questions: [] } as never, ...(answered ? { answered } : {}) });

const shape = (items: Item[]) =>
  transcriptRows(items).map((r) => ("steps" in r ? `steps:${r.steps.length}` : "item" in r ? `${r.item.t}${r.activity ? `+${r.activity.length}` : ""}` : `work:${r.activity.length}`));

const layout = (items: Item[], opts: TranscriptRowsOptions = {}) =>
  transcriptRows(items, opts).map((r) => ("steps" in r ? `steps:${r.steps.length}` : "item" in r ? `${r.item.t}${r.activity ? `+${r.activity.length}` : ""}` : `work:${r.activity.length}`));

describe("what a turn looks like once it is laid out", () => {
  it("files each run of work under the sentence it followed", () => {
    expect(shape([me("u1", "go"), said("s1", "on it"), ran("t1"), ran("t2"), said("s2", "done")]))
      .toEqual(["user", "say+2", "say"]);
  });

  // A line typed into a running turn used to sit here from the moment it was
  // typed. It split the turn at that point, so every tool call that followed
  // was filed under an instruction the model had not read — the transcript
  // reporting work as done about a line that had not been sent.
  it("leaves a queued line out rather than splitting the turn it was typed into", () => {
    const withQueued = [me("u1", "go"), said("s1", "on it"), me("u2", "also this", true), ran("t1"), said("s2", "done")];
    expect(shape(withQueued)).toEqual(shape([me("u1", "go"), said("s1", "on it"), ran("t1"), said("s2", "done")]));
  });

  it("draws the line as soon as the kernel has taken it", () => {
    expect(shape([me("u1", "go"), said("s1", "on it"), me("u2", "also this")])).toEqual(["user", "say", "user"]);
  });

  // A model that calls tools with no answer yet still streams a message, often
  // with a blank thought. That message draws nothing, so work filed under it
  // would draw nothing either.
  it("files work under the sentence that is drawn, not a blank one before it", () => {
    const blank: Item = { t: "say", id: "s0", text: "", reasoning: "\n", done: true };
    expect(shape([me("u1", "go"), blank, ran("t1"), ran("t2"), said("s1", "found it"), ran("t3"), said("s2", "done")]))
      .toEqual(["user", "say", "say+3", "say"]);
  });

  it("files a started plan's work under its card, and a proposal's nowhere but its sentence", () => {
    const plan = (verdict?: string): Item => ({ t: "approval", id: "p1", a: { id: "a1", tool: "exit_plan_mode", subject: "", kind: "plan" }, verdict });
    expect(shape([me("u1", "go"), said("s1", "plan:"), plan("start"), ran("t1"), ran("t2"), said("s2", "done")]))
      .toEqual(["user", "say", "approval+2", "say"]);
    expect(shape([me("u1", "go"), said("s1", "plan:"), plan(), ran("t1")])).toEqual(["user", "say+1", "approval"]);
    expect(shape([me("u1", "go"), said("s1", "plan:"), plan("revise"), ran("t1")])).toEqual(["user", "say+1", "approval"]);
  });

  it("leaves the plan's own list updates out of the work its card hosts, but not a refused one, and not elsewhere", () => {
    const plan: Item = { t: "approval", id: "p1", a: { id: "a1", tool: "exit_plan_mode", subject: "", kind: "plan" }, verdict: "start" };
    const todo = (id: string, err?: string): Item => ({ t: "tool", id, tool: { id, name: "todo_write", err } as never, running: false, children: [] });
    expect(shape([me("u1", "go"), said("s1", "plan:"), plan, todo("w1"), ran("t1"), todo("w2"), said("s2", "done")]))
      .toEqual(["user", "say", "approval+1", "say"]);
    expect(shape([me("u1", "go"), said("s1", "plan:"), plan, todo("w1"), said("s2", "done")])).toEqual(["user", "say", "approval", "say"]);
    expect(shape([me("u1", "go"), said("s1", "plan:"), plan, todo("w1", "refused")])).toEqual(["user", "say", "approval+1"]);
    expect(shape([me("u1", "go"), said("s1", "on it"), todo("w1"), ran("t1")])).toEqual(["user", "say+2"]);
  });

  it("keeps work under the model that did it while no sentence has come yet", () => {
    const blank: Item = { t: "say", id: "s0", text: "", reasoning: "\n", done: true };
    expect(shape([me("u1", "go"), blank, ran("t1"), ran("t2")])).toEqual(["user", "steps:1"]);
  });
});

describe("process rows gathered into one block", () => {
  it("gathers consecutive thinking-and-tool steps, and breaks at a sentence with words", () => {
    expect(shape([
      me("u", "go"),
      thought("a", "weighing it"), ran("t1"),
      thought("b", "more"), ran("t2"),
      said("s1", "found it"),
      thought("c", "changing"), ran("t3"),
      said("s2", "done"),
    ])).toEqual(["user", "steps:2", "say", "steps:1", "say"]);
  });

  it("breaks the block at an ask, an approval or a notice", () => {
    const n: Item = { t: "notice", id: "n1", level: "info", text: "note" };
    expect(shape([me("u", "go"), thought("a", "one"), ran("t1"), n, thought("b", "two"), ask("k1")])).toEqual(["user", "steps:1", "notice", "steps:1", "ask"]);
  });

  it("keeps process notices inside the block and lets a person-facing notice break it", () => {
    expect(shape([
      me("u", "go"), thought("a", "one"), ran("t1"),
      notice("n1", "job_started"), ran("t2"), notice("n2", "job_finished", "warn"),
      notice("n3", "await_user"), thought("b", "two"),
    ])).toEqual(["user", "steps:3", "notice", "steps:1"]);
  });

  it("counts process notices and their warnings in the block stats", () => {
    const rows: Row[] = [
      { activity: [ran("t1")] },
      { item: notice("n1", "job_started") },
      { item: notice("n2", "job_failed", "warn") },
      { item: notice("n3", "await_user") },
    ];
    expect(stepStats(rows, () => 1)).toEqual({ calls: 1, failures: 1, thoughts: 0, words: 0, notices: 2, warns: 1 });
  });

  it("gathers work that has no sentence above it into a step too", () => {
    expect(shape([me("u", "go"), ran("t1"), ran("t2")])).toEqual(["user", "steps:1"]);
  });

  it("keeps a block live while the row after it is still the running turn's last, until more content follows", () => {
    const items = [me("u", "go"), thought("a", "one"), ran("t1"), { ...said("s1", "found it"), done: false } as Item];
    const block = transcriptRows(items, { running: true }).find((r) => "steps" in r)!;
    expect("steps" in block && block.turnLive).toBe(true);
    expect("steps" in block && block.live).toBe(true);

    const settled = [me("u", "go"), thought("a", "one"), ran("t1"), said("s1", "found it")];
    const done = transcriptRows(settled, { running: true }).find((r) => "steps" in r)!;
    // The reply was finished, but it is still the last thing said: it may be the
    // final answer, so the block stays open until more content follows.
    expect("steps" in done && done.live).toBe(true);
    expect("steps" in done && done.turnLive).toBe(true);

    const more = [...settled, thought("b", "still going")];
    const after = transcriptRows(more, { running: true }).find((r) => "steps" in r)!;
    expect("steps" in after && after.live).toBe(false);
    expect("steps" in after && after.turnLive).toBe(true);
  });

  it("marks a block not live once its turn is no longer the running one", () => {
    const items = [me("u", "go"), thought("a", "one"), ran("t1")];
    const block = transcriptRows(items).find((r) => "steps" in r)!;
    expect("steps" in block && block.live).toBe(false);
    expect("steps" in block && block.turnLive).toBe(false);
  });

  it("keeps a block live for the running turn when a steer enters it", () => {
    const steer: Item = { t: "user", id: "st", text: "also", steer: true };
    const items = [me("u", "go"), thought("a", "one"), ran("t1"), steer, thought("b", "two"), ran("t2")];
    const blocks = transcriptRows(items, { running: true }).filter((r) => "steps" in r);
    expect(blocks.length).toBe(2);
    expect(blocks.every((b) => "steps" in b && b.turnLive)).toBe(true);
  });

  it("says what a block did: calls, failures, thoughts and words", () => {
    const failed: Item = { t: "tool", id: "bad", tool: { id: "bad", name: "bash", err: "exit 1" } as never, running: false, children: [] };
    const rows = transcriptRows([me("u", "go"), thought("a", "one"), ran("t1"), failed, thought("b", "two")]);
    const block = rows.find((r) => "steps" in r)!;
    expect("steps" in block && stepStats(block.steps, (item) => (item.t === "tool" && item.tool.err ? 1 : 0))).toEqual({ calls: 2, failures: 1, thoughts: 2, words: 0, notices: 0, warns: 0 });
  });
});

describe("scope: which intermediate content joins the process block", () => {
  it("measures replies in display columns: CJK two, ASCII one", () => {
    expect(displayWidth("abc")).toBe(3);
    expect(displayWidth("你好")).toBe(4);
    expect(displayWidth("继续 nv6：")).toBe(10);
  });

  it("steps leaves every reply with words outside and folds only pure steps", () => {
    expect(layout([me("u", "q"), said("s1", "let me look"), ran("t1"), said("s2", "found it"), ran("t2"), said("s3", "done")], { scope: "steps" }))
      .toEqual(["user", "say+1", "say+1", "say"]);
  });

  it("short folds a reply up to the width together with its work, and keeps longer replies", () => {
    const wide = "这是一段比较长的中间说明，用来确认超过阈值之后不会被折进过程块里面去。".repeat(3);
    const items = [me("u", "q"), said("s1", "继续：查一下"), ran("t1"), said("s2", wide), ran("t2"), said("s3", "done")];
    expect(layout(items, { scope: "short", shortWidth: 160 })).toEqual(["user", "steps:1", "say+1", "say"]);
    expect(layout(items, { scope: "short", shortWidth: 5 })).toEqual(["user", "say+1", "say+1", "say"]);
  });

  it("all folds every middle reply and its work before the final reply", () => {
    expect(layout([me("u", "q"), said("s1", "a"), ran("t1"), said("s2", "b"), ran("t2"), said("s3", "done")], { scope: "all" }))
      .toEqual(["user", "steps:2", "say"]);
  });

  it("never folds the segment's last reply even when it is short", () => {
    expect(layout([me("u", "q"), said("s1", "a"), said("s2", "ok")], { scope: "all" })).toEqual(["user", "steps:1", "say"]);
    expect(layout([me("u", "q"), said("s1", "answer")], { scope: "short" })).toEqual(["user", "say"]);
  });

  it("keeps a trailing reasoning-only step after the final reply as its own block", () => {
    expect(layout([me("u", "q"), said("s1", "looking"), ran("t1"), said("s2", "the answer"), thought("th", "weighing it")], { scope: "all" }))
      .toEqual(["user", "steps:1", "say", "steps:1"]);
  });

  it("is off unless asked for, so an unconfigured transcript reads as it always did", () => {
    expect(layout([me("u", "q"), said("s1", "a"), ran("t1"), said("s2", "done")])).toEqual(["user", "say+1", "say"]);
  });
});

describe("gates split a turn into segments", () => {
  const plan = (verdict?: string): Item => ({ t: "approval", id: "p1", a: { id: "a1", tool: "exit_plan_mode", subject: "", kind: "plan" }, verdict });

  it("keeps the last reply before a plan gate even in the widest scope", () => {
    const items = [me("u", "q"), said("s1", "我先说明计划"), plan("start"), said("s2", "开始执行"), ran("t1"), said("s3", "完成")];
    expect(layout(items, { scope: "all" })).toEqual(["user", "say", "approval", "steps:1", "say"]);
  });

  it("keeps the work hosted by a started plan card on the card", () => {
    const items = [me("u", "q"), said("s1", "plan:"), plan("start"), ran("t1"), said("s2", "found it"), ran("t2"), said("s3", "done")];
    expect(layout(items, { scope: "all" })).toEqual(["user", "say", "approval+1", "steps:1", "say"]);
  });

  it("treats an ask as a gate too", () => {
    const items = [me("u", "q"), said("s1", "先看这一项"), ask("k1"), said("s2", "下一项"), ran("t1"), said("s3", "完成")];
    expect(layout(items, { scope: "all" })).toEqual(["user", "say", "ask", "steps:1", "say"]);
  });

  it("keeps a settled gate in place as well", () => {
    const items = [me("u", "q"), said("s1", "done"), plan("start"), said("s2", "next"), said("s3", "final")];
    expect(layout(items, { scope: "short" })).toEqual(["user", "say", "approval", "steps:1", "say"]);
  });
});

describe("process block timing metadata", () => {
  it("marks a running block live while the reply after it is still streaming", () => {
    const items = [me("u", "q"), said("s1", "继续：查一下"), ran("t1"), { ...said("s2", "found it"), done: false } as Item];
    const block = transcriptRows(items, { running: true, scope: "short" }).find((r) => "steps" in r)!;
    expect("steps" in block && block.live).toBe(true);
    expect("steps" in block && block.turnLive).toBe(true);

    const settled = [me("u", "q"), said("s1", "继续：查一下"), ran("t1"), said("s2", "found it")];
    const done = transcriptRows(settled, { running: true, scope: "short" }).find((r) => "steps" in r)!;
    expect("steps" in done && done.live).toBe(true);
    expect("steps" in done && done.turnLive).toBe(true);

    const more = [...settled, thought("a", "more work")];
    const after = transcriptRows(more, { running: true, scope: "short" }).find((r) => "steps" in r)!;
    expect("steps" in after && after.live).toBe(false);
    expect("steps" in after && after.turnLive).toBe(true);
  });
});

describe("which sentences repeat a speaker already on screen", () => {
  const by = (id: string, model?: string): Item => ({ t: "say", id, text: id, done: true, model });
  const names = (items: Item[]) => [...repeatedSpeakers(items)];

  it("marks every sentence after the first until the user speaks", () => {
    expect(names([me("u1", "a"), by("s1"), ran("t1"), by("s2"), by("s3"), me("u2", "b"), by("s4")])).toEqual(["s2", "s3"]);
  });

  it("keeps the header where the model changes", () => {
    expect(names([me("u1", "a"), by("s1", "m1"), by("s2", "m2"), by("s3", "m2")])).toEqual(["s3"]);
  });

  it("does not let a queued line or an empty sentence reset or stand in", () => {
    expect(names([me("u1", "a"), by("s1"), me("q", "later", true), { t: "say", id: "e", text: "", done: false }, by("s2")])).toEqual(["s2"]);
  });
});

describe("keeping a set when nothing in it changed", () => {
  it("compares members, not references", () => {
    expect(sameMembers(new Set(["a", "b"]), new Set(["b", "a"]))).toBe(true);
    expect(sameMembers(new Set(["a"]), new Set(["a", "b"]))).toBe(false);
    expect(sameMembers(new Set(["a", "c"]), new Set(["a", "b"]))).toBe(false);
  });
});
it("keeps published action surfaces outside work disclosures",()=>{
 const item: Item={t:"tool",id:"surface",running:false,children:[],tool:{id:"call",name:"render_surface",readOnly:true,args:JSON.stringify({spec_version:1,body:[{kind:"button",label:"Continue",actionId:"continue"}]}),output:'{"nonblocking":true}'}};
 expect(transcriptRows([item])).toEqual([{item}]);
});
it("keeps a completed dashboard visible and leaves failed publications as tools", () => {
 const item: Item = { t: "tool", id: "dashboard", running: false, children: [], tool: { name: "render_surface", readOnly: true, args: JSON.stringify({ spec_version: 1, body: [{ kind: "dashboard", dataset: { categories: ["Jan"], series: [{ id: "sales", label: "Sales", values: [10] }] } } ] }), output: "Displayed" } };
 expect(transcriptRows([item])).toEqual([{ item }]);
 const failed = { ...item, tool: { ...item.tool, err: "refused" } };
 expect(transcriptRows([failed])).toEqual([{ steps: [{ activity: [failed] }], id: "dashboard", live: false, turnLive: false }]);
});
