import { useLayoutEffect, useEffect, useRef, useState } from 'react';
import { useModel } from '@umijs/max';
import { createClient, ConnectError, Code } from '@connectrpc/connect';
import {
  Alert,
  Button,
  Drawer,
  Empty,
  Grid,
  Modal,
  Select,
  Segmented,
  Space,
  Spin,
  Tag,
  Upload,
} from 'antd';
import {
  PaperClipOutlined,
  PlusOutlined,
  HistoryOutlined,
  ArrowDownOutlined,
} from '@ant-design/icons';
import {
  Conversations,
  Sender,
  Welcome,
  Prompts,
  Attachments,
  Bubble,
} from '@ant-design/x';
import {
  AgentService,
  type Assistant,
  type Conversation,
  type FileRef,
  type Run,
} from '@/gen/agent/v1/agent_pb';
import { transport } from '@/services/system/rpc';
import { getToken } from '@/utils/auth';
import { mergeEvent, running } from './events';
import Card from './Card';
import {
  capability,
  restore,
  submission,
  type View,
  type Surface,
  type Submission,
} from './surface';
import { grantTree, flatten, type Grant } from '../system/Role/permissions';
import { fetchMenu } from '@/services/system/menu';
import styles from './index.less';

const api = createClient(AgentService, transport);
const hydrate = (run: Run, signal?: AbortSignal): Promise<View> =>
  restore(
    run,
    async (afterSequence) =>
      (await api.listEvents({ runId: run.runId, afterSequence }, { signal }))
        .events
  ).catch((e) => {
    // 只在非鉴权错误时保留已获准的文本快照，卡片缺页不能阻断原审批入口。
    if (
      signal?.aborted ||
      [Code.PermissionDenied, Code.Unauthenticated].includes(
        ConnectError.from(e).code
      )
    )
      throw e;
    return { ...run, incompatible: true };
  });
const states: Record<string, string> = {
  queued: '排队中',
  running: '生成中',
  waiting: '等待确认',
  deciding: '核对提交结果中',
  completed: '已完成',
  rejected: '已拒绝',
  cancelled: '已停止',
  expired: '确认已过期',
  failed: '处理失败',
  interrupted: '运行中断',
};
type LocalTask = { edits: Record<string, Set<string>>; pending?: Submission };
type Draft = { text: string; files: FileRef[]; key?: string };

// 换号后卸载整棵会话树，旧草稿与订阅不跨账号复用。
export default function AssistantPage() {
  const { initialState } = useModel('@@initialState');
  const user = initialState?.currentUser;
  if (!user?.permissions?.includes('agent.assistant.use'))
    return <Empty description="暂无助手权限" />;
  return <Workspace key={JSON.stringify([user.id, user.permissions])} />;
}

// 会话切换只断开订阅。草稿和未知提交结果随会话保留在内存。
function Workspace() {
  const [agents, setAgents] = useState<Assistant[]>([]),
    [agent, setAgent] = useState('');
  const [sessions, setSessions] = useState<Conversation[]>([]),
    [sid, select] = useState('');
  const [next, page] = useState(0n),
    [drawer, open] = useState(false),
    [busy, loading] = useState(false),
    [error, fail] = useState(false);
  const local = useRef(new Map<string, LocalTask>());
  const drafts = useRef(new Map<string, Draft>()),
    request = useRef<string>(undefined),
    token = useRef(getToken());
  const narrow = !Grid.useBreakpoint().md;
  const refresh = async (before = 0n) => {
    loading(true);
    fail(false);
    try {
      const [a, c] = await Promise.all([
        api.listAgents({}),
        api.listSessions({ before }),
      ]);
      if (token.current !== getToken()) return;
      setAgents(a.items);
      setAgent((old) => old || a.items[0]?.name || '');
      setSessions((old) => (before ? [...old, ...c.items] : c.items));
      page(c.next);
      if (!before) select((old) => old || c.items[0]?.sessionId || '');
    } catch {
      fail(true);
    } finally {
      loading(false);
    }
  };
  useEffect(() => {
    void refresh();
  }, []);
  const create = async () => {
    if (busy || !agent) return;
    loading(true);
    fail(false);
    request.current ??= crypto.randomUUID();
    try {
      const { item } = await api.createSession({
        agent,
        requestId: request.current,
      });
      if (!item || token.current !== getToken()) return;
      request.current = undefined;
      setSessions((old) => [
        item,
        ...old.filter((v) => v.sessionId !== item.sessionId),
      ]);
      select(item.sessionId);
      open(false);
    } catch {
      fail(true);
    } finally {
      loading(false);
    }
  };
  const sidebar = (
    <aside className={styles.sidebar}>
      {agents.length > 1 && (
        <Select
          aria-label="新对话助手"
          value={agent}
          onChange={(v) => {
            request.current = undefined;
            setAgent(v);
          }}
          options={agents.map((a) => ({ label: a.description, value: a.name }))}
        />
      )}
      <Button
        type="primary"
        icon={<PlusOutlined />}
        loading={busy}
        disabled={!agent}
        onClick={create}
      >
        新建对话
      </Button>
      <Conversations
        activeKey={sid}
        onActiveChange={(id) => {
          select(String(id));
          open(false);
        }}
        items={sessions.map((c) => ({ key: c.sessionId, label: c.title }))}
      />
      {!!next && (
        <Button disabled={busy} onClick={() => refresh(next)}>
          更多对话
        </Button>
      )}
    </aside>
  );
  return (
    <section className={styles.workspace}>
      {narrow ? (
        <Drawer
          title="历史对话"
          placement="left"
          open={drawer}
          onClose={() => open(false)}
        >
          {sidebar}
        </Drawer>
      ) : (
        sidebar
      )}
      <main className={styles.main}>
        <header>
          {narrow && (
            <Button
              aria-label="历史对话"
              icon={<HistoryOutlined />}
              onClick={() => open(true)}
            />
          )}
          <strong>
            {agents.find(
              (a) => a.name === sessions.find((c) => c.sessionId === sid)?.agent
            )?.description || '后台助手'}
          </strong>
        </header>
        {error && (
          <Alert
            type="error"
            title="助手连接失败"
            action={<Button onClick={() => refresh()}>重新连接</Button>}
          />
        )}
        {sid ? (
          <Chat
            key={sid}
            sid={sid}
            drafts={drafts.current}
            local={local.current}
            rename={(title) =>
              setSessions((old) =>
                old.map((c) => (c.sessionId === sid ? { ...c, title } : c))
              )
            }
          />
        ) : busy ? (
          <Spin />
        ) : (
          <Empty description="新建对话后即可开始">
            <Button disabled={!agent} onClick={create}>
              新建对话
            </Button>
          </Empty>
        )}
      </main>
    </section>
  );
}

// 以会话为生命周期。停止、确认、上传和历史响应都要匹配原登录身份。
function Chat({
  sid,
  drafts,
  local,
  rename,
}: {
  sid: string;
  drafts: Map<string, Draft>;
  local: Map<string, LocalTask>;
  rename: (title: string) => void;
}) {
  const [runs, setRuns] = useState<View[]>([]),
    [draft, setDraft] = useState<Draft>(
      drafts.get(sid) ?? { text: '', files: [] }
    );
  const [next, page] = useState(0n),
    [busy, loading] = useState(true),
    [error, fail] = useState(''),
    [review, show] = useState(''),
    [retry, reconnect] = useState(0);
  const [ready, setReady] = useState(false),
    [uploadFailed, block] = useState(false);
  const token = useRef(getToken()),
    alive = useRef(true),
    composing = useRef(false),
    sender = useRef<React.ComponentRef<typeof Sender>>(null),
    list = useRef<React.ComponentRef<typeof Bubble.List>>(null);
  const current = () => alive.current && token.current === getToken();
  const [desk, setDesk] = useState(false),
    [target, choose] = useState(''),
    [roots, setRoots] = useState<Grant[]>([]),
    [edits, edit] = useState<Record<string, Set<string>>>(
      local.get(sid)?.edits ?? {}
    ),
    [pending, freeze] = useState<Submission | undefined>(
      local.get(sid)?.pending
    );
  useEffect(() => {
    if (current()) local.set(sid, { edits, pending });
  }, [sid, edits, pending]);
  const latch = useRef(false);
  const { initialState } = useModel('@@initialState');
  const permissions = initialState?.currentUser?.permissions ?? [];
  const editable =
    permissions.includes('system.role.update') &&
    permissions.includes('system.menu.list');
  const tasks = runs.flatMap((run) =>
    (run.cards ?? []).map((card) => ({ card, run }))
  );
  const task = tasks.find((t) => t.card.id === target) ?? tasks.at(-1);
  const labels = new Map(flatten(roots).map((n) => [n.id, n.label]));
  const needsMenus = !!tasks.length && permissions.includes('system.menu.list');
  useEffect(() => {
    if (!needsMenus) return;
    let live = true;
    void fetchMenu({ for_role: 1 })
      .then(({ data }) => {
        if (live && current()) setRoots(grantTree(data));
      })
      .catch((e) => {
        if (live && current() && !denied(e))
          fail('菜单目录暂不可用，仅显示授权编号');
      });
    return () => {
      live = false;
    };
  }, [needsMenus, retry]);
  useEffect(() => {
    if (
      !Object.keys(edits).length &&
      !pending &&
      !draft.text &&
      !draft.files.length
    )
      return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = true;
    };
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [edits, pending, draft]);
  // 失去授权后不再接受该会话中的任何迟到响应。
  function denied(e: unknown) {
    if (
      ![Code.Unauthenticated, Code.PermissionDenied].includes(
        ConnectError.from(e).code
      )
    )
      return false;
    alive.current = false;
    setRuns([]);
    setReady(false);
    drafts.clear();
    local.clear();
    setDraft({ text: '', files: [] });
    edit({});
    setRoots([]);
    freeze(undefined);
    show('');
    setDesk(false);
    fail('权限已变化，请重新打开会话');
    return true;
  }
  const last = runs.at(-1),
    waiting = last?.state === 'waiting',
    active = running(last),
    locked = busy || active || waiting || !!pending || !ready;
  const update = (d: Draft) => {
    drafts.set(sid, d);
    setDraft(d);
  };
  const accept = (r: View) =>
    setRuns((old) => {
      const prev = old.find((x) => x.runId === r.runId);
      if (!prev) return [...old, r];
      return prev.sequence >= r.sequence
        ? old
        : old.map((x) => (x === prev ? { ...prev, ...r } : x));
    });
  const load = async (before = 0n) => {
    loading(true);
    fail('');
    try {
      const data = await api.getSession({ sessionId: sid, before });
      if (!current()) return;
      const history = await Promise.all(
        data.runs.reverse().map((r) => hydrate(r))
      );
      if (!current()) return;
      setRuns((old) => (before ? [...history, ...old] : history));
      page(data.next);
      setReady(true);
      if (pending && history.some((r) => r.requestId === pending.requestId))
        freeze(undefined);
      if (!before && data.item) rename(data.item.title);
      if (draft.key && history.some((x) => x.requestId === draft.key))
        update({ text: '', files: [] });
    } catch (e) {
      if (current() && !denied(e)) fail('对话加载失败');
    } finally {
      loading(false);
    }
  };
  useEffect(() => {
    alive.current = true;
    void load();
    return () => {
      alive.current = false;
    };
  }, []);
  // 自动续订沿用最后确认的序号。事件缺口先查快照，授权失败立即清屏。
  useEffect(() => {
    if (!last || !active) return;
    const ctl = new AbortController();
    const signal = ctl.signal;
    async function watch(snapshot: View) {
      let r = snapshot;
      for (let i = 0; i < 4 && running(r) && !signal.aborted; i++) {
        try {
          if (i) {
            const data = await api.getRun({ runId: r.runId }, { signal });
            if (!data.run || !current() || signal.aborted) return;
            r = await hydrate(data.run, signal);
            if (signal.aborted || !current()) return;
            accept(r);
            if (!running(r)) return;
          }
          for await (const { event } of api.streamEvents(
            { runId: r.runId, afterSequence: r.sequence },
            { signal }
          )) {
            if (!current() || signal.aborted) return;
            if (event) {
              r = mergeEvent(r, event);
              accept(r);
            }
          }
        } catch (e) {
          if (signal.aborted || !current()) return;
          if (denied(e)) return;
        }
        if (running(r))
          await new Promise((resolve) => setTimeout(resolve, 500 * (i + 1)));
      }
      if (!signal.aborted && current() && running(r)) fail('回复连接已中断');
    }
    void watch(last);
    return () => ctl.abort();
  }, [last?.runId, active, retry]);
  const submit = async () => {
    if (
      !current() ||
      locked ||
      composing.current ||
      !draft.text.trim() ||
      uploadFailed
    )
      return;
    const requestId = draft.key ?? crypto.randomUUID();
    update({ ...draft, key: requestId });
    loading(true);
    fail('');
    try {
      const { run } = await api.createRun({
        sessionId: sid,
        requestId,
        prompt: draft.text,
        ui: capability,
        fileIds: draft.files.map((f) => f.id),
      });
      if (!current() || !run) return;
      if (!runs.length) rename(Array.from(run.prompt).slice(0, 32).join(''));
      const view = await hydrate(run);
      if (!current()) return;
      accept(view);
      setDesk(false);
      update({ text: '', files: [] });
    } catch (e) {
      if (current() && !denied(e))
        fail('发送结果未知，原样重试不会重复创建任务');
    } finally {
      loading(false);
    }
  };
  const decide = async (approve?: boolean) => {
    if (!current() || !last || busy || latch.current) return;
    if (
      approve !== undefined &&
      (!waiting ||
        !last.approval ||
        review !== last.approval.id ||
        Number(last.approval.expiresAt) <= Date.now())
    )
      return;
    latch.current = true;
    loading(true);
    fail('');
    show('');
    const runId = last.runId;
    try {
      const { run } =
        approve === undefined
          ? await api.cancelRun({ runId })
          : await api.confirmRun({
              runId,
              approvalId: last.approval?.id,
              digest: last.approval?.digest,
              approve,
            });
      if (current() && run) accept(run);
    } catch (e) {
      if (current() && !denied(e)) fail('操作结果待核对，请刷新对话');
    } finally {
      latch.current = false;
      loading(false);
    }
  };
  const upload = async (file: File) => {
    loading(true);
    block(false);
    try {
      const result = await api.uploadFile({
        sessionId: sid,
        name: file.name,
        content: new Uint8Array(await file.arrayBuffer()),
      });
      if (current() && result.file)
        update({
          ...draft,
          key: undefined,
          files: [...draft.files, result.file],
        });
    } catch {
      block(true);
    } finally {
      loading(false);
    }
  };
  const download = async (file: FileRef) => {
    try {
      const data = await api.downloadFile({ sessionId: sid, fileId: file.id });
      if (!current()) return;
      const link = document.createElement('a');
      link.href = URL.createObjectURL(
        new Blob([new Uint8Array(data.content)], { type: 'text/plain' })
      );
      link.download = file.name;
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    } catch {
      fail('文件下载失败');
    }
  };
  // 新会话加载完毕后聚焦输入框。历史翻页和流式更新不抢焦点。
  useEffect(() => {
    if (ready) sender.current?.focus();
  }, [ready]);
  const approval = waiting ? last?.approval : undefined;
  // 模式和定位只改变本地视图，不影响订阅游标。
  function locate(expanded: boolean, id = task?.card.id) {
    if (id) choose(id);
    setDesk(expanded);
    focus.current = id ? (expanded ? 'back-' : 'open-') + id : '';
  }
  const focus = useRef('');
  useLayoutEffect(() => {
    if (!focus.current) return;
    const button = document.getElementById(focus.current);
    if (button) {
      button.focus();
      focus.current = '';
    }
  }, [desk, target, runs]);
  async function act(request: Submission) {
    if (!current() || busy || active || waiting || latch.current || !ready)
      return;
    latch.current = true;
    freeze(request);
    loading(true);
    fail('');
    try {
      const { run } = await api.submitUIAction(request);
      if (!current() || !run) return;
      const view = await hydrate(run);
      if (!current()) return;
      accept(view);
      freeze(undefined);
      if (
        request.action.context &&
        ['waiting', 'completed'].includes(run.state)
      )
        edit((old) => {
          const next = { ...old };
          delete next[request.action.surfaceId];
          return next;
        });
      if (view.cards?.length) locate(desk, view.cards.at(-1)?.id);
      else setDesk(false);
    } catch (e) {
      if (!current() || denied(e)) return;
      if (
        [
          Code.InvalidArgument,
          Code.FailedPrecondition,
          Code.Unimplemented,
          Code.NotFound,
          Code.Aborted,
        ].includes(ConnectError.from(e).code)
      ) {
        freeze(undefined);
        fail('当前操作不可用，请重新查询角色');
      } else freeze(request);
    } finally {
      latch.current = false;
      loading(false);
    }
  }
  function renderCard(run: View, card: Surface, expanded: boolean) {
    const data = card.data;
    return (
      <Card
        key={card.id}
        card={card}
        expanded={expanded}
        roots={roots}
        labels={labels}
        status={states[run.state]}
        disabled={
          locked ||
          run.state !== 'completed' ||
          !permissions.includes('system.role.read')
        }
        editable={editable}
        selected={edits[card.id]}
        change={(ids) => {
          if (current() && !locked) edit((old) => ({ ...old, [card.id]: ids }));
        }}
        open={() => locate(!expanded, card.id)}
        submit={(ids) => void act(submission(card, ids))}
        review={
          run === last &&
          approval &&
          'approvalId' in data &&
          data.approvalId === approval.id
            ? () => show(approval.id)
            : undefined
        }
      />
    );
  }
  // 等待确认时流已结束，期限到达后重新读取服务端状态。
  useEffect(() => {
    if (!approval) return;
    const timer = setTimeout(() => {
      show('');
      void load();
    }, Math.max(1000, Number(approval.expiresAt) - Date.now() + 600));
    return () => clearTimeout(timer);
  }, [approval]);
  return (
    <>
      <span role="status" className={styles.srOnly}>
        {last ? states[last.state] : ''}
      </span>
      <Space wrap>
        <Segmented
          options={['对话', '工作台']}
          value={desk ? '工作台' : '对话'}
          onChange={(v) => locate(v === '工作台')}
        />
        {desk && task && (
          <Select
            aria-label="选择任务"
            style={{ width: 210 }}
            value={task.card.id}
            onChange={choose}
            options={tasks.map(({ card, run }, i) => ({
              value: card.id,
              label:
                i +
                1 +
                ' · ' +
                ('name' in card.data ? card.data.name : '菜单草案') +
                ' · ' +
                states[run.state],
            }))}
          />
        )}
      </Space>
      <div className={styles.body} style={{ display: desk ? 'flex' : 'none' }}>
        {task ? (
          <div key={task.card.id}>
            <small>{task.run.prompt}</small>
            <div>{task.run.reason || task.run.text}</div>
            {renderCard(task.run, task.card, true)}
          </div>
        ) : (
          <Empty description="暂无任务卡片，可在对话中查询角色">
            <Button onClick={() => locate(false)}>返回对话</Button>
          </Empty>
        )}
      </div>
      <div className={styles.body} style={{ display: desk ? 'none' : 'flex' }}>
        {!!next && (
          <Button disabled={busy} onClick={() => load(next)}>
            更早的消息
          </Button>
        )}
        {!ready && busy ? (
          <Spin />
        ) : !runs.length && ready ? (
          <div className={styles.welcome}>
            <Welcome
              title="有什么需要帮忙的？"
              description="可以查询角色权限，或先起草菜单调整方案。涉及变更时会请你确认。"
            />
            <Prompts
              items={['查询角色的菜单权限', '起草角色菜单调整方案'].map(
                (label) => ({ key: label, label })
              )}
              onItemClick={({ data }) =>
                update({ ...draft, key: undefined, text: String(data.label) })
              }
            />
          </div>
        ) : (
          <Bubble.List
            ref={list}
            items={runs.flatMap((r) => [
              {
                key: r.runId + '-q',
                role: 'user',
                content: <span>{r.prompt}</span>,
              },
              {
                key: r.runId,
                role: 'ai',
                content: (
                  <div>
                    {r.text || states[r.state]}
                    {r.incompatible && (
                      <Alert
                        type="info"
                        title="此卡片不兼容，已保留文本与审批状态"
                      />
                    )}
                    {r.cards?.map((card) => renderCard(r, card, false))}
                    {r.reason && <Alert type="warning" title={r.reason} />}
                  </div>
                ),
                footer: (
                  <Space wrap>
                    {r.text && <Tag>{states[r.state]}</Tag>}
                    {r.tools.map((t) => (
                      <Tag key={t.id}>
                        {t.name === 'read_role' ? '查询角色' : '调整草案'} ·{' '}
                        {states[t.state]}
                      </Tag>
                    ))}
                    {r.files.map((f) => (
                      <Button
                        type="link"
                        key={f.id}
                        onClick={() => download(f)}
                      >
                        {f.name}
                      </Button>
                    ))}
                    {r.usage.map((v) => (
                      <small key={v.id}>
                        {v.model} · 输入 {v.inputTokens ?? '未知'} / 输出{' '}
                        {v.outputTokens ?? '未知'} 词元
                      </small>
                    ))}
                  </Space>
                ),
              },
            ])}
          />
        )}
      </div>
      {error && (
        <Alert
          type="warning"
          title={error}
          action={
            <Button
              onClick={() => {
                if (!alive.current) {
                  window.location.reload();
                  return;
                }
                fail('');
                reconnect((x) => x + 1);
                void load();
              }}
            >
              刷新对话
            </Button>
          }
        />
      )}
      {pending && !busy && (
        <Alert
          type="warning"
          title="操作结果未知"
          action={
            <Button
              disabled={busy || waiting || active}
              onClick={() => act(pending)}
            >
              原样重试
            </Button>
          }
        />
      )}
      {approval && (
        <Alert
          type="warning"
          title="需要你确认角色变更"
          action={<Button onClick={() => show(approval.id)}>查看变更</Button>}
        />
      )}
      <Modal
        title="确认角色菜单变更"
        open={!!approval && review === approval.id}
        onCancel={() => show('')}
        footer={
          <Space>
            <Button onClick={() => show('')}>稍后处理</Button>
            <Button onClick={() => decide(false)}>拒绝</Button>
            <Button
              type="primary"
              disabled={busy || Number(approval?.expiresAt) <= Date.now()}
              onClick={() => decide(true)}
            >
              确认执行
            </Button>
          </Space>
        }
      >
        <p>{approval?.summary}</p>
        <p>有效期至 {new Date(Number(approval?.expiresAt)).toLocaleString()}</p>
      </Modal>
      {uploadFailed && (
        <Alert
          type="error"
          title="上传失败，请重新选择文件或关闭提示移除失败项"
          closable
          onClose={() => block(false)}
        />
      )}
      <div className={styles.controls}>
        <Attachments
          accept=".txt,.md"
          disabled={locked || draft.files.length >= 3}
          items={draft.files.map((f) => ({
            uid: f.id,
            name: f.name,
            status: 'done',
          }))}
          beforeUpload={(f) => {
            if (f.size > 32768) block(true);
            else void upload(f);
            return Upload.LIST_IGNORE;
          }}
          onRemove={(f) =>
            update({
              ...draft,
              key: undefined,
              files: draft.files.filter((v) => v.id !== f.uid),
            })
          }
        >
          <Button
            type="text"
            disabled={locked || draft.files.length >= 3}
            icon={<PaperClipOutlined />}
          >
            添加文本
          </Button>
        </Attachments>
        <small>TXT / MD，每份最多 32 KB，内容将发送给 DeepSeek</small>
        <Button
          type="text"
          aria-label="回到最新消息"
          icon={<ArrowDownOutlined />}
          onClick={() =>
            desk ? locate(false) : list.current?.scrollTo({ top: 'bottom' })
          }
        />
      </div>
      <div
        onCompositionStart={() => {
          composing.current = true;
        }}
        onCompositionEnd={() => {
          composing.current = false;
        }}
      >
        <Sender
          ref={sender}
          placeholder="输入消息，Shift + Enter 换行"
          readOnly={locked}
          value={draft.text}
          onChange={(text) => update({ ...draft, key: undefined, text })}
          onKeyDown={(e) => {
            // 自定义发送按钮时 X 的默认按钮没有挂载，键盘和点击统一走同一提交入口。
            if (e.nativeEvent.isComposing || composing.current) return false;
            if (
              e.key === 'Enter' &&
              !e.shiftKey &&
              !e.altKey &&
              !e.ctrlKey &&
              !e.metaKey
            ) {
              e.preventDefault();
              if (!e.repeat) void submit();
              return false;
            }
            return undefined;
          }}
          suffix={
            active ? (
              <Button
                disabled={busy || last?.state === 'deciding'}
                onClick={() => decide()}
              >
                停止
              </Button>
            ) : (
              <Button
                type="primary"
                disabled={locked || !draft.text.trim() || uploadFailed}
                onClick={submit}
              >
                {draft.key ? '重试' : '发送'}
              </Button>
            )
          }
        />
      </div>
    </>
  );
}
