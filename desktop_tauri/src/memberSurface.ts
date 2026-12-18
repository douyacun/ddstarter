// 三端独立发行。维护仓通过 CLI 测试核对同名适配器，确保使用同一份目录约束。
export const capability = { version: 'v0.9', catalogId: 'urn:ddstarter:member:text:1' };
export type ResultRun = {
  runId?: string;
  sequence?: bigint | string;
  state?: string;
  text?: string;
  ui?: { version?: string; catalogId?: string };
};
export type Frame = {
  runId?: string;
  sequence?: string | bigint;
  ui?: { toolName?: string; payload?: string | Uint8Array };
  snapshot?: ResultRun;
};

/** 仅读取已完成会员结果的三帧与终态，不允许不精确的游标。 */
export function cursor(run: ResultRun) {
  const seq = Number(run.sequence);
  return run.runId &&
    run.text &&
    run.state === 'completed' &&
    run.ui?.catalogId === capability.catalogId &&
    run.ui.version === capability.version &&
    Number.isSafeInteger(seq) &&
    seq >= 4
    ? seq - 4
    : undefined;
}

/** Unicode 码点和换行数与引擎一致。正文永远不作为布局解析。 */
export function counts(text: string) {
  return { characters: Array.from(text).length, lines: text.split('\n').length };
}

// 逐层比较精确键集合，不依赖服务端 JSON 属性顺序。
function matches(value: unknown, expected: unknown): boolean {
  if (value === expected) return true;
  if (
    !value ||
    !expected ||
    typeof value !== 'object' ||
    typeof expected !== 'object' ||
    Array.isArray(value) !== Array.isArray(expected)
  )
    return false;
  return (
    Object.keys(value).length === Object.keys(expected).length &&
    Object.entries(expected).every(
      ([key, item]) =>
        Object.prototype.hasOwnProperty.call(value, key) &&
        matches((value as Record<string, unknown>)[key], item)
    )
  );
}

/** 只接受当前快照对应的 TextResult。未知组件、动作、缺帧和跨运行数据降级到原文。 */
export function readSurface(
  run: ResultRun,
  frames: Frame[],
  decode: (v: string | Uint8Array) => string
) {
  const after = cursor(run);
  if (
    after === undefined ||
    frames.length !== 4 ||
    frames.some((e, i) => e.runId !== run.runId || Number(e.sequence) !== after + i + 1)
  )
    return;
  const last = frames[3].snapshot;
  if (!last || last.runId !== run.runId || cursor(last) !== after || last.text !== run.text) return;
  const { version, catalogId } = capability,
    surfaceId = run.runId + '-member_text',
    value = counts(run.text!);
  const expected = [
    { version, createSurface: { surfaceId, catalogId } },
    {
      version,
      updateComponents: {
        surfaceId,
        components: [{ id: 'root', component: 'TextResult', value: { path: '/result' } }],
      },
    },
    { version, updateDataModel: { surfaceId, path: '/result', value } },
  ];
  try {
    for (let i = 0; i < 3; i++) {
      const ui = frames[i].ui;
      if (
        ui?.toolName !== 'member_text' ||
        !ui.payload ||
        ui.payload.length > Math.ceil(16384 / 3) * 4
      )
        return;
      const raw = decode(ui.payload);
      if (raw.length > 16384 || !matches(JSON.parse(raw), expected[i])) return;
    }
    return value;
  } catch {
    return;
  }
}
