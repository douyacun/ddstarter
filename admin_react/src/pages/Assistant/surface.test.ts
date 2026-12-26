/** @jest-environment node */
import { mergeEvent } from './events';
import { capability, isQueryCard, restore, submission, type View } from './surface';
import type { RunEvent } from '@ddstarter/proto/agent/v1/agent_pb';

// 生成工程不包含维护仓 docs，内嵌首版目录的两组固定指令。
const golden = [
  {
    createSurface: {
      catalogId: 'urn:ddstarter:admin:roles:1',
      surfaceId: 'demo-read_role',
    },
    version: 'v0.9',
  },
  {
    updateComponents: {
      components: [
        {
          component: 'RoleResult',
          draft: {
            event: {
              context: { menus: { path: '/result/menus' } },
              name: 'draft_role_menus',
            },
          },
          id: 'root',
          refresh: { event: { name: 'read_role' } },
          value: { path: '/result' },
        },
      ],
      surfaceId: 'demo-read_role',
    },
    version: 'v0.9',
  },
  {
    updateDataModel: {
      path: '/result',
      surfaceId: 'demo-read_role',
      value: {
        id: 88,
        name: '示例',
        version:
          'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        menus: [3],
      },
    },
    version: 'v0.9',
  },
  {
    createSurface: {
      catalogId: 'urn:ddstarter:admin:roles:1',
      surfaceId: 'demo-draft_role_menus',
    },
    version: 'v0.9',
  },
  {
    updateComponents: {
      components: [
        { component: 'MenuDiff', id: 'root', value: { path: '/result' } },
      ],
      surfaceId: 'demo-draft_role_menus',
    },
    version: 'v0.9',
  },
  {
    updateDataModel: {
      path: '/result',
      surfaceId: 'demo-draft_role_menus',
      value: { after: [8], approvalId: 'example', before: [3] },
    },
    version: 'v0.9',
  },
];
const run = {
  runId: 'demo',
  ui: capability,
  sequence: 0n,
  state: 'completed',
  text: '原文',
} as View;
function frames(messages: unknown[] = golden): RunEvent[] {
  return messages.map(
    (msg, i) =>
      ({
        runId: 'demo',
        sequence: BigInt(i + 1),
        payload: {
          case: 'ui',
          value: {
            toolName: i < 3 ? 'read_role' : 'draft_role_menus',
            payload: new TextEncoder().encode(JSON.stringify(msg)),
          },
        },
      } as RunEvent)
  );
}
test('分页恢复只补齐界面，快照与重复事件保留卡片和修订号', async () => {
  const events = frames();
  const list = jest.fn(async (after: bigint) =>
    events.slice(Number(after), Number(after) + 2)
  );
  const view = await restore({ ...run, sequence: 6n }, list);
  expect(list).toHaveBeenCalledTimes(3);
  expect(view.cards?.map((c) => c.revision)).toEqual([3n, 6n]);
  expect(view.text).toBe(run.text);
  expect(mergeEvent(view, events[5])).toBe(view);
  const end = mergeEvent(view, {
    runId: 'demo',
    sequence: 7n,
    payload: { case: 'snapshot', value: { ...run, sequence: 7n } },
  } as RunEvent);
  expect(end.cards).toBe(view.cards);
  const ids = new Set(['8']);
  const req = submission(view.cards![0], ids);
  ids.clear();
  expect(req.action.context?.menus).toEqual([8n]);
  expect(req.revision).toBe(3n);
  expect(submission(view.cards![0]).action.name).toBe('read_role');
});
test('旧端、缺口和越过快照的事件不能执行动作', async () => {
  const events = frames();
  const list = jest.fn(async () => events);
  await restore({ ...run, ui: undefined, sequence: 3n }, list);
  expect(list).not.toHaveBeenCalled();
  expect(() => mergeEvent(run, events[2])).toThrow();
  expect(
    (await restore({ ...run, sequence: 3n }, async () => events.slice(1)))
      .incompatible
  ).toBe(true);
  const partial = await restore({ ...run, sequence: 2n }, list);
  expect(partial.cards).toBeUndefined();
  expect(mergeEvent(partial, events[2]).cards).toHaveLength(1);
});
test('远程目录、未知组件、附加动作与异常菜单只降级当前卡', () => {
  const raw = JSON.stringify(golden);
  for (const bad of [
    raw.replace(capability.catalogId, 'https://example.invalid'),
    raw.replace('RoleResult', 'HTML'),
    raw.replace('"refresh":', '"extra":{},"refresh":'),
    ...[[0], [-1], [3, 3], [9007199254740992]].map((ids) =>
      raw.replace('[3]', JSON.stringify(ids))
    ),
  ]) {
    const view = frames(JSON.parse(bad)).reduce(mergeEvent, run);
    expect(view.incompatible).toBe(true);
    expect(view.cards?.map((c) => c.id)).toEqual(['demo-draft_role_menus']);
  }
});

test('历史回复副本不占用附件，保留用户同名上传',async()=>{
 const uploaded={id:'input',name:'回复.txt'}
 const copy={id:'output',name:'回复.txt'}
 const original={...run,sequence:1n,files:[uploaded]} as View
 const first={runId:run.runId,sequence:1n,payload:{case:'snapshot',value:original}} as RunEvent
 for(const ui of [undefined,capability]){
  for(const files of [[uploaded],[uploaded,copy],[copy]]){
   const view=await restore({...original,ui,files} as View,async()=>[first])
   expect(view.files).toEqual(files.includes(uploaded)?[uploaded]:[])
  }
 }
})

test('通用查询只接受匹配工具的只读卡片', async () => {
  const tool = 'list_users';
  const surfaceId = 'demo-' + tool;
  const data = { tool, result: JSON.stringify({ items: [{ id: '42', name: 'Demo' }] }) };
  const read = async (extra: object) => {
    const root = { id: 'root', component: 'AdminQuery', value: { path: '/result' }, ...extra };
    const events = frames([
      { version: capability.version, createSurface: { surfaceId, catalogId: capability.catalogId } },
      { version: capability.version, updateComponents: { surfaceId, components: [root] } },
      { version: capability.version, updateDataModel: { surfaceId, path: '/result', value: data } },
    ]);
    for (const event of events) {
      if (event.payload.case === 'ui') event.payload.value.toolName = tool;
    }
    return restore({ ...run, sequence: 3n }, async () => events);
  };
  const card = (await read({})).cards![0];
  expect(card.data).toEqual(data);
  expect(isQueryCard(card)).toBe(true);
  expect((await read({ event: { name: 'draft_delete_user' } })).incompatible).toBe(true);
});
