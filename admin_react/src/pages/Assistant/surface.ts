import { queryTools } from './skills';
import type { XAgentCommand_v0_9 as Command } from '@ant-design/x-card';
import type { Run, RunEvent, TurnVersions } from '@ddstarter/proto/agent/v1/agent_pb';

export const capability = {
  version: 'v0.9',
  catalogId: 'urn:ddstarter:admin:roles:1',
} as const;
export type Role = {
  id: number;
  name: string;
  version: string;
  menus: number[];
};
export type Diff = { approvalId: string; before: number[]; after: number[] };
export type Surface = {
  id: string;
  runId: string;
  revision: bigint;
  commands: Command[];
  data: Role | Diff | { result: string; tool: string };
};
/** 只读查询在聊天区保留入口，详情由工作台按需呈现。 */
export function isQueryCard(card: Surface): card is Surface & { data: { tool: string; result: string } } {
  return 'tool' in card.data;
}

export type View = Run & {
  versions?:TurnVersions;
  cards?: Surface[];
  frames?: RunEvent[];
  incompatible?: boolean;
};
export type Submission = {
  parentRunId?:string;
  runId: string;
  revision: bigint;
  requestId: string;
  action: {
    name: string;
    surfaceId: string;
    sourceComponentId: string;
    timestamp: string;
    context?: { menus: bigint[] };
  };
};

const integer = (v: unknown): v is number =>
  typeof v === 'number' && Number.isSafeInteger(v) && v > 0;
const menus = (v: unknown) =>
  Array.isArray(v) &&
  v.length <= 200 &&
  v.every(integer) &&
  new Set(v).size === v.length;

// 仅接受已冻结的目录结构。逐层核对字段，禁止外部目录、附加动作、动态路径及任意子树。
function matches(input: unknown, expected: unknown): boolean {
  if (input === expected) return true;
  if (
    !input ||
    !expected ||
    typeof input !== 'object' ||
    typeof expected !== 'object' ||
    Array.isArray(input) !== Array.isArray(expected)
  )
    return false;
  return (
    Object.keys(input).length === Object.keys(expected).length &&
    Object.entries(expected).every(
      ([k, v]) =>
        Object.hasOwn(input, k) &&
        matches((input as Record<string, unknown>)[k], v)
    )
  );
}

function parse(run: View, frames: RunEvent[]): Surface {
  const tool =
    frames[0].payload.case === 'ui' ? frames[0].payload.value.toolName : '';
  const role = tool === 'read_role';
  const query = queryTools.has(tool);
  if (!query && !role && tool !== 'draft_role_menus') throw Error();
  const id = run.runId + '-' + tool;
  const commands = frames.map(({ payload }) => {
    if (
      payload.case !== 'ui' ||
      payload.value.toolName !== tool ||
      payload.value.payload.length > 16384
    )
      throw Error();
    return JSON.parse(
      new TextDecoder('utf-8', { fatal: true }).decode(payload.value.payload)
    );
  });
  const { version, catalogId } = capability;
  const common = { id: 'root', value: { path: '/result' } };
  const root = query ? { ...common, component: 'AdminQuery' } : role
    ? {
        ...common,
        component: 'RoleResult',
        refresh: { event: { name: 'read_role' } },
        draft: {
          event: {
            name: 'draft_role_menus',
            context: { menus: { path: '/result/menus' } },
          },
        },
      }
    : { ...common, component: 'MenuDiff' };
  const data = commands[2]?.updateDataModel?.value;
  if (
    !data ||
    !matches(commands, [
      { version, createSurface: { surfaceId: id, catalogId } },
      { version, updateComponents: { surfaceId: id, components: [root] } },
      {
        version,
        updateDataModel: { surfaceId: id, path: '/result', value: data },
      },
    ])
  )
    throw Error();
  if (query) {
    if (!matches(data, { result: data.result, tool }) || typeof data.result !== 'string') throw Error();
    const result = JSON.parse(data.result);
    if (!result || typeof result !== 'object' || Array.isArray(result)) throw Error();
  } else if (role) {
    if (
      !matches(data, {
        id: data.id,
        name: data.name,
        version: data.version,
        menus: data.menus,
      }) ||
      !integer(data.id) ||
      typeof data.name !== 'string' ||
      new TextEncoder().encode(data.name).length > 512 ||
      typeof data.version !== 'string' ||
      !/^([a-f0-9]{64})$/.test(data.version) ||
      !menus(data.menus)
    )
      throw Error();
  } else if (
    !matches(data, {
      before: data.before,
      after: data.after,
      approvalId: data.approvalId,
    }) ||
    !menus(data.before) ||
    !menus(data.after) ||
    typeof data.approvalId !== 'string' ||
    !/^[\w-]{1,80}$/.test(data.approvalId)
  )
    throw Error();
  return { id, runId: run.runId, commands, data, revision: frames[2].sequence };
}

// 仅完整的三条指令可见。错误卡片独立降级，不能阻塞后续文本、状态或确认。
export function collect(run: View, event: RunEvent): View {
  if (event.payload.case !== 'ui') return run;
  if (
    run.ui?.version !== capability.version ||
    run.ui.catalogId !== capability.catalogId
  )
    return { ...run, incompatible: true };
  const frames = [...(run.frames ?? []), event];
  if (frames.length < 3) return { ...run, frames };
  const cards = run.cards ?? [];
  try {
    const card = parse(run, frames);
    if (cards.length >= queryTools.size + 2 || cards.some((c) => c.id === card.id)) throw Error();
    return { ...run, frames: [], cards: [...cards, card] };
  } catch {
    return { ...run, frames: [], incompatible: true };
  }
}

// 快照不包含组件树。只恢复快照游标之前的 UI，不执行历史动作，也不把旧文本再次拼接。
export async function restore(
  run: Run,
  list: (after: bigint) => Promise<RunEvent[]>
): Promise<View> {
  // 旧引擎会在生成结束后追加回复副本。首条快照记录原始上传，不能按文件名误删同名附件。
  const legacy = run.files?.at(-1)?.name === '回复.txt';
  if (!run.ui && !legacy) return run;
  let view: View = run;
  let cursor = 0n;
  while (cursor < run.sequence) {
    const events = await list(cursor);
    if (!events.length) return { ...run, incompatible: true };
    for (const event of events) {
      if (event.runId !== run.runId || event.sequence !== cursor + 1n)
        return { ...run, incompatible: true };
      if (legacy && cursor === 0n && event.payload.case === 'snapshot' && event.payload.value.runId === run.runId) {
        const original = event.payload.value.files;
        if (!original.some(f => f.id === run.files.at(-1)?.id)) {
          view = { ...view, files: run.files.slice(0, -1) };
        }
      }
      if (!run.ui) return view;
      cursor = event.sequence;
      view = collect(view, event);
      if (cursor === run.sequence) break;
    }
  }
  return view;
}

// 重试使用首次提交时冻结的整个请求，不能重新生成时间或改变菜单。
export function submission(card: Surface, selected?: Set<string>): Submission {
  return {
    runId: card.runId,
    revision: card.revision,
    requestId: crypto.randomUUID(),
    action: {
      surfaceId: card.id,
      sourceComponentId: 'root',
      timestamp: new Date().toISOString(),
      name: selected ? 'draft_role_menus' : 'read_role',
      context: selected ? { menus: Array.from(selected, BigInt) } : undefined,
    },
  };
}
