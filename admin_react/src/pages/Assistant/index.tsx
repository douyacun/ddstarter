import chinese from '@/locales/zh-CN/chat';
import { msg, type MessageKey } from '@/i18n';
import {
  useContext,
  lazy,
  Suspense,
  useLayoutEffect,
  useEffect,
  useRef,
  useMemo,
  useState,
} from 'react';
import { getLocale, useModel, useIntl } from '@umijs/max';
import { ConnectError, Code } from '@connectrpc/connect';
import {
  Input,
  Popover,
  Alert,
  Button,
  Empty,
  Modal,
  Select,
  Typography,
  Space,
  Spin,
  Upload,
} from 'antd';
import {
  EditOutlined,
  LeftOutlined,
  RightOutlined,
  PaperClipOutlined,
  ArrowDownOutlined,
  ArrowUpOutlined,
  LayoutOutlined,
  CloseOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  FormOutlined,
  AppstoreOutlined,
  LoadingOutlined,
  CheckCircleOutlined,
  ExclamationCircleOutlined,
} from '@ant-design/icons';
import { Sender, Attachments, Bubble } from '@ant-design/x';
import {
  type Assistant,
  type FileRef,
  type Run,
} from '@/gen/agent/v1/agent_pb';
import {
  AssistantContext,
  api,
  type Draft,
  type LocalTask,
} from './Navigation';
import { getToken } from '@/utils/auth';
import { mergeEvent, running, showRunStatus } from './events';
import Card from './Card';
import {
  capability,
  restore,
  submission,
  type View,
  type Surface,
  type Submission,
} from './surface';
import { menuLabels } from '../system/Menu/filter';
import { grantTree, flatten } from '../system/Role/permissions';
import { fetchMenu } from '@/services/system/menu';
import styles from './index.less';
import { canRegenerate, timeLabel, timestamp } from './timeline';
import { availableSkills, toolLabel } from './skills';

// 仅隐藏输入区的技能快捷入口，工具调用仍由服务端授权。
const showSkillShortcuts = false;
const Markdown = lazy(() => import('./Markdown'));
const hydrate = (run: Run, signal?: AbortSignal): Promise<View> =>
  restore(
    run,
    async (afterSequence) =>
      (await api.listEvents({ runId: run.runId, afterSequence }, { signal }))
        .events,
  ).catch((e) => {
    // 只在非鉴权错误时保留已获准的文本快照，卡片缺页不能阻断原审批入口。
    if (
      signal?.aborted ||
      [Code.PermissionDenied, Code.Unauthenticated].includes(
        ConnectError.from(e).code,
      )
    )
      throw e;
    return { ...run, incompatible: true };
  });
const states: Record<string, string> = {
  get queued() { return msg('chat.queued'); },
  get running() { return msg('chat.running'); },
  get waiting() { return msg('chat.waiting'); },
  get deciding() { return msg('chat.deciding'); },
  get completed() { return msg('chat.completed'); },
  get rejected() { return msg('chat.rejected'); },
  get cancelled() { return msg('chat.cancelled'); },
  get expired() { return msg('chat.expired'); },
  get failed() { return msg('chat.failed'); },
  get interrupted() { return msg('chat.interrupted'); },
};
// 换号后卸载整棵会话树，旧草稿与订阅不跨账号复用。
export default function AssistantPage() {
  useIntl();
  const { initialState } = useModel('@@initialState');
  const user = initialState?.currentUser;
  if (user?.permissions?.includes('agent.assistant.setup')) {
    return (
      <Alert
        type="info"
        showIcon
        title={msg('chat.setup')}
        description={
          <>
            <p>
              {msg('chat.env', { key: 'DEEPSEEK_API_KEY' })}
            </p>
            {msg('chat.restart', { command: 'ddstarter start' })}
          </>
        }
      />
    );
  }
  if (!user?.permissions?.includes('agent.assistant.use'))
    return <Empty description={msg('chat.denied')} />;
  return <Workspace key={JSON.stringify([user.id, user.permissions])} />;
}

// 仅在切换会话时重建 Chat，首次发送拿到真实编号后保留输入框和订阅。
// 只翻译模板内置助手的默认描述，保留自定义名称和描述。
function assistantLabel(agent: Assistant) {
  if (agent.name === 'assistant' && (!agent.description || agent.description === chinese['chat.assistant']))
    return msg('chat.assistant');
  return agent.description || agent.name;
}

function Workspace() {
  const nav = useContext(AssistantContext)!;
  const { sid, view, creating, refresh, navigate, update } = nav;
  const [agents, setAgents] = useState<Assistant[]>();
  const [error, fail] = useState(false);
  const [retry, reconnect] = useState(0);
  const token = useRef(getToken());
  const workspace = useRef<HTMLElement>(null);
  useEffect(() => {
    // 手机软键盘弹出时，可视区域可能小于动态视口。
    const viewport = window.visualViewport;
    if (!viewport) return;
    const resize = () => {
      if (viewport.scale === 1) {
        workspace.current?.style.setProperty('--chat-height', `${viewport.height}px`);
      }
    };
    resize();
    viewport.addEventListener('resize', resize);
    return () => viewport.removeEventListener('resize', resize);
  }, []);
  const agent = nav.agent || agents?.[0]?.name || '';
  useEffect(() => {
    let live = true;
    fail(false);
    void api
      .listAgents({})
      .then((res) => {
        if (live && token.current === getToken()) setAgents(res.items);
      })
      .catch(() => {
        if (live) fail(true);
      });
    return () => {
      live = false;
    };
  }, [retry]);
  async function create(requestId: string) {
    update({ creating: true });
    try {
      const { item } = await api.createSession({ agent, requestId });
      if (!item || token.current !== getToken()) throw new Error();
      update({ sid: item.sessionId, agent });
      refresh();
      return item.sessionId;
    } finally {
      update({ creating: false });
    }
  }

  return (
    <section ref={workspace} className={styles.workspace}>
      <main className={styles.main}>
        {error ? (
          <Alert
            type="error"
            title={msg('chat.connection')}
            action={
              <Button onClick={() => reconnect((v) => v + 1)}>{msg('chat.reconnect')}</Button>
            }
          />
        ) : !agents ? (
          <Spin />
        ) : agents.length ? (
          <Chat
            key={view}
            actions={
              showSkillShortcuts
                ? agents.find((a) => a.name === agent)?.skillActions ?? []
                : []
            }
            initialSid={sid}
            drafts={nav.drafts}
            local={nav.local}
            create={create}
            refresh={refresh}
            toolbar={
              agents.length > 1 ? (
                <Select
                  aria-label={msg('chat.select')}
                  disabled={creating}
                  value={agent}
                  variant="borderless"
                  onChange={(v) => navigate('', v)}
                  options={agents.map((a) => ({
                    value: a.name,
                    label: assistantLabel(a),
                  }))}
                />
              ) : (
                <strong>{assistantLabel(agents[0])}</strong>
              )
            }
          />
        ) : (
          <Empty description={msg('chat.none')} />
        )}
      </main>
    </section>
  );
}

// 只呈现服务端记录的调用与结果，工具耗时不代表整轮耗时。
function Progress({ run, open }: { run: View; open: (id: string) => void }) {
  const live = running(run);
  const current = run.tools.find((t) => t.state === 'running');
  if (!run.tools.length) return null;
  return (
    <details className={styles.progress} open={live}>
      <summary>
        {current ? (
          <>
            <LoadingOutlined /> {msg('chat.using', { tool: toolLabel(current.name) })}
          </>
        ) : (
          <>
            {run.tools.length > 1 ? msg('chat.steps', { count: run.tools.length }) : msg('chat.log')}
          </>
        )}
      </summary>
      <ol>
        {run.tools.map((t, i) => {
          const card = run.cards?.find(
            (c) => c.id === run.runId + '-' + t.name,
          );
          const icon =
            t.state === 'completed' ? (
              <CheckCircleOutlined style={{ color: '#22805b' }} />
            ) : t.state === 'running' ? (
              <LoadingOutlined />
            ) : (
              <ExclamationCircleOutlined style={{ color: '#ba531a' }} />
            );
          return (
            <li key={t.id}>
              {icon}
              <span>{toolLabel(t.name)}</span>
              <small>
                {t.state === 'running'
                  ? msg('chat.executing')
                  : states[t.state] || msg('chat.unknown')}
                {t.elapsedMs > 0n ? ' · ' + t.elapsedMs + ' ms' : ''}
              </small>
              {card &&
                run.tools.findIndex((other) => other.name === t.name) === i && (
                  <Button
                    type="link"
                    size="small"
                    onClick={() => open(card.id)}
                  >
                    {msg('chat.view')}
                  </Button>
                )}
            </li>
          );
        })}
      </ol>
    </details>
  );
}
// 版本编号只用于选择已有分支，切换不会再次请求模型。
function Versions({
  ids,
  id,
  label,
  disabled,
  select,
}: {
  ids?: string[];
  id: string;
  label: string;
  disabled: boolean;
  select: (id: string) => void;
}) {
  if (!ids || ids.length < 2) return null;
  const index = ids.indexOf(id);
  if (index < 0) return null;
  return (
    <span className={styles.versions}>
      <Button
        size="small"
        type="text"
        aria-label={msg('chat.previous', { label })}
        icon={<LeftOutlined />}
        disabled={disabled || index === 0}
        onClick={() => select(ids[index - 1])}
      />
      <span>
        {index + 1} / {ids.length}
      </span>
      <Button
        size="small"
        type="text"
        aria-label={msg('chat.next', { label })}
        icon={<RightOutlined />}
        disabled={disabled || index === ids.length - 1}
        onClick={() => select(ids[index + 1])}
      />
    </span>
  );
}

function Chat({
  actions,
  initialSid,
  drafts,
  local,
  create,
  refresh,
  toolbar,
}: {
  actions: string[];
  initialSid: string;
  drafts: Map<string, Draft>;
  local: Map<string, LocalTask>;
  create: (key: string) => Promise<string>;
  refresh: () => void;
  toolbar: React.ReactNode;
}) {
  const session = useRef(initialSid);
  const request = useRef<string>(undefined);
  const sid = session.current;
  async function ensureSession() {
    if (!session.current) {
      request.current ??= crypto.randomUUID();
      session.current = await create(request.current);
      if (!current()) throw new Error();
      if (drafts.has('')) {
        drafts.set(session.current, drafts.get('')!);
        drafts.delete('');
      }
    }
    return session.current;
  }
  // 分支写入结果不明时先核对最新快照，不自动重放生成请求。
  const [verifyVersion, setVerifyVersion] = useState(false);
  const [branch, setBranch] = useState(local.get(sid)?.branch ?? '');
  const [editor, setEditor] = useState<{
    id: string;
    text: string;
    key?: string;
  }>();
  const [runs, setRuns] = useState<View[]>([]),
    [draft, setDraft] = useState<Draft>(
      drafts.get(sid) ?? { text: '', files: [] },
    );
  const [next, page] = useState(0n),
    [busy, loading] = useState(!!sid),
    [error, fail] = useState<MessageKey | ''>(''),
    [review, show] = useState(''),
    [retry, reconnect] = useState(0);
  const [ready, setReady] = useState(!sid),
    [uploadFailed, block] = useState(false);
  const token = useRef(getToken()),
    alive = useRef(true),
    composing = useRef(false),
    sender = useRef<React.ComponentRef<typeof Sender>>(null),
    list = useRef<React.ComponentRef<typeof Bubble.List>>(null);
  const current = () => alive.current && token.current === getToken();
  const [desk, setDesk] = useState(false),
    [target, choose] = useState(''),
    [menus, setMenus] = useState<API.Menu[]>([]),
    [edits, edit] = useState<Record<string, Set<string>>>(
      local.get(sid)?.edits ?? {},
    ),
    [pending, freeze] = useState<Submission | undefined>(
      local.get(sid)?.pending,
    );
  useEffect(() => {
    if (current()) local.set(sid, { edits, pending, branch });
  }, [sid, edits, pending, branch]);
  const latch = useRef(false);
  const intl = useIntl();
  const { initialState } = useModel('@@initialState');
  const permissions = initialState?.currentUser?.permissions ?? [];
  const editable =
    permissions.includes('system.role.update') &&
    permissions.includes('system.menu.list');
  const tasks = runs.flatMap((run) =>
    (run.cards ?? []).map((card) => ({ card, run })),
  );
  const task = tasks.find((t) => t.card.id === target) ?? tasks.at(-1);
  const roots = useMemo(() => grantTree(menuLabels(menus, intl.messages)), [menus, intl]);
  const labels = new Map(flatten(roots).map((n) => [n.id, n.label]));
  const needsMenus = !!tasks.length && permissions.includes('system.menu.list');
  useEffect(() => {
    if (!needsMenus) return;
    let live = true;
    void fetchMenu({ for_role: 1 })
      .then(({ data }) => {
        if (live && current()) setMenus(data);
      })
      .catch((e) => {
        if (live && current() && !denied(e))
          fail('chat.catalog');
      });
    return () => {
      live = false;
    };
  }, [needsMenus, retry]);
  useEffect(() => {
    if (
      !Object.keys(edits).length &&
      !pending &&
      !editor &&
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
  }, [edits, pending, draft, editor]);
  // 失去授权后不再接受该会话中的任何迟到响应。
  function denied(e: unknown) {
    if (
      ![Code.Unauthenticated, Code.PermissionDenied].includes(
        ConnectError.from(e).code,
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
    setMenus([]);
    freeze(undefined);
    show('');
    setDesk(false);
    fail('chat.permissions');
    return true;
  }
  const last = runs.at(-1),
    waiting = last?.state === 'waiting',
    active = running(last),
    blocked = busy || active || waiting || !!pending || !ready || verifyVersion,
    locked = blocked || !!editor;
  const switchBranch = (id: string) => {
    if (locked || draft.key) return;
    void load(0n, id);
  };
  const update = (d: Draft) => {
    drafts.set(session.current, d);
    setDraft(d);
  };
  const empty = ready && !runs.length;
  const [showLatest, setShowLatest] = useState(false);
  const [skillsOpen, setSkillsOpen] = useState(false);
  const [cursor, setCursor] = useState(0);
  const skills = availableSkills(actions);
  const slash = /^\/[^\s/]*$/.test(draft.text);
  const matches = availableSkills(actions, slash ? draft.text.slice(1) : '');
  const pick = (item: (typeof skills)[number]) => {
    if (locked) return;
    const prefix =
      skills.find((v) => draft.text.startsWith(v.prompt))?.prompt ?? '';
    const text = slash
      ? item.prompt
      : item.prompt + draft.text.slice(prefix.length);
    update({ ...draft, key: undefined, text });
    setSkillsOpen(false);
    sender.current?.focus({ cursor: 'end' });
  };
  const shownCard = useRef('');
  const accept = (r: View) => {
    setBranch(r.runId);
    const id = r.cards?.at(-1)?.id;
    if (id && id !== shownCard.current) {
      shownCard.current = id;
      choose(id);
      setDesk(true);
    }
    setRuns((old) => {
      const prev = old.find((x) => x.runId === r.runId);
      if (!prev) return [...old, r];
      return prev.sequence >= r.sequence
        ? old
        : old.map((x) => (x === prev ? { ...prev, ...r } : x));
    });
  };
  const load = async (before = 0n, branchRunId = branch) => {
    if (!sid) return;
    loading(true);
    fail('');
    try {
      const data = await api.getSession({
        sessionId: sid,
        before,
        branchRunId,
      });
      if (!current()) return;
      const history = await Promise.all(
        data.runs.reverse().map(async (r) => ({
          ...(await hydrate(r)),
          versions: data.versions.find((v) => v.runId === r.runId),
        })),
      );
      if (!current()) return;
      if (!before) {
        setBranch(history.at(-1)?.runId ?? '');
        setVerifyVersion(false);
        if (
          editor &&
          (branchRunId !== branch ||
            history.some((r) => r.requestId === editor.key))
        )
          setEditor(undefined);
        if (branchRunId !== branch || verifyVersion) {
          setDesk(false);
          choose('');
          show('');
          setShowLatest(false);
          requestAnimationFrame(() =>
            list.current?.scrollTo({ top: 'bottom' }),
          );
        }
      }
      setRuns((old) => (before ? [...history, ...old] : history));
      page(data.next);
      setReady(true);
      if (pending && history.some((r) => r.requestId === pending.requestId))
        freeze(undefined);

      if (draft.key && history.some((x) => x.requestId === draft.key))
        update({ text: '', files: [] });
    } catch (e) {
      if (current() && !denied(e)) fail('chat.load');
    } finally {
      loading(false);
    }
  };
  useEffect(() => {
    alive.current = true;
    if (sid) void load();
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
            { signal },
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
      if (!signal.aborted && current() && running(r)) fail('chat.disconnected');
    }
    void watch(last);
    return () => ctl.abort();
  }, [last?.runId, active, retry]);
  const submit = async (input = draft, source?: View, regenerate = false) => {
    if (
      !current() ||
      (source ? blocked : locked) ||
      composing.current ||
      latch.current ||
      !input.text.trim() ||
      uploadFailed
    )
      return;
    latch.current = true;
    const requestId = input.key ?? crypto.randomUUID();
    if (!source) update({ ...input, key: requestId });
    else if (!regenerate)
      setEditor({ id: source.runId, text: input.text, key: requestId });
    loading(true);
    fail('');
    try {
      const { run } = await api.createRun({
        sessionId: await ensureSession(),
        requestId,
        prompt: input.text,
        parentRunId: source ? undefined : last?.runId,
        replaceRunId: source?.runId,
        regenerate,
        ui: capability,
        fileIds: input.files.map((f) => f.id),
      });
      if (!current() || !run) return;
      if (source) {
        setEditor(undefined);
        setBranch(run.runId);
        setVerifyVersion(true);
        await load(0n, run.runId);
        return;
      }
      if (!runs.length) refresh();
      const view = await hydrate(run);
      if (!current()) return;
      accept(view);
      update({ text: '', files: [] });
    } catch (e) {
      if (current() && !denied(e)) {
        if (source) {
          setVerifyVersion(true);
          setBranch('');
          setEditor(undefined);
        }
        fail(
          source
            ? 'chat.version'
            : 'chat.sendUnknown',
        );
      }
    } finally {
      latch.current = false;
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
      if (current() && !denied(e)) fail('chat.check');
    } finally {
      latch.current = false;
      loading(false);
    }
  };
  const upload = async (file: File) => {
    loading(true);
    block(false);
    try {
      const content = new Uint8Array(await file.arrayBuffer());
      if (!current()) return;
      const result = await api.uploadFile({
        sessionId: await ensureSession(),
        name: file.name,
        content,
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
        new Blob([new Uint8Array(data.content)], { type: 'text/plain' }),
      );
      link.download = file.name;
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    } catch {
      fail('chat.download');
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
      if (!view.cards?.length) setDesk(false);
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
        fail('chat.invalid');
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
        selectedTask={!expanded && desk && task?.card.id === card.id}
        key={card.id}
        card={card}
        expanded={expanded}
        roots={roots}
        labels={labels}
        status={
          expanded && !run.reason && run.state !== 'completed'
            ? states[run.state]
            : undefined
        }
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
        submit={(ids) =>
          void act({ ...submission(card, ids), parentRunId: last?.runId })
        }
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
    const timer = setTimeout(
      () => {
        show('');
        void load();
      },
      Math.max(1000, Number(approval.expiresAt) - Date.now() + 600),
    );
    return () => clearTimeout(timer);
  }, [approval]);
  return (
    <>
      <span role="status" className={styles.srOnly}>
        {last ? states[last.state] : ''}
      </span>
      <header>
        {toolbar}
        {task && (
          <Button
            className={styles.workspaceButton}
            type={desk ? 'default' : 'text'}
            icon={<LayoutOutlined />}
            onClick={() => locate(!desk)}
          >
            {msg('chat.workspace')}{tasks.length > 1 ? ' · ' + tasks.length : ''}
          </Button>
        )}
      </header>
      <div className={styles.split}>
        <section className={styles.thread} data-empty={empty}>
          <div className={styles.body} data-empty={empty}>
            {!!next && (
              <Button
                disabled={busy || verifyVersion}
                onClick={() => load(next)}
              >
                {msg('chat.earlier')}
              </Button>
            )}
            {!ready && busy ? (
              <Spin />
            ) : !runs.length && ready ? (
              <div className={styles.welcome}>
                <img alt="" width="42" height="42" src="/logo.svg" />
                <h1>{msg('chat.welcome')}</h1>
              </div>
            ) : (
              <Bubble.List
                ref={list}
                onScroll={(e) => {
                  const box = e.currentTarget;
                  // Bubble.List 的反向布局以 0 为底，普通布局以最大滚动距离为底。
                  const distance =
                    getComputedStyle(box).flexDirection === 'column-reverse'
                      ? -box.scrollTop
                      : box.scrollHeight - box.clientHeight - box.scrollTop;
                  setShowLatest(distance > 80);
                }}
                role={{
                  user: {
                    placement: 'end',
                    styles: {
                      content: {
                        background: 'var(--ant-color-primary-bg, #eaf2ff)',
                        whiteSpace: 'pre-wrap',
                      },
                    },
                  },
                  system: { variant: 'borderless' },
                  ai: {
                    variant: 'borderless',
                  },
                }}
                items={runs.flatMap((r, i) => {
                  const stamp = timeLabel(r, runs[i - 1]);
                  const editing = editor?.id === r.runId;
                  const disableChange = locked || !!draft.key || uploadFailed;
                  return [
                    ...(stamp
                      ? [
                          {
                            key: r.runId + '-time',
                            role: 'system',
                            content: (
                              <time className={styles.stamp}>{stamp}</time>
                            ),
                          },
                        ]
                      : []),
                    {
                      key: r.runId + '-q',
                      role: 'user',
                      className: styles.message,
                      content:
                        editing && editor ? (
                          <div className={styles.editBox}>
                            <Input.TextArea
                              aria-label={msg('chat.edit')}
                              autoFocus
                              variant="borderless"
                              autoSize={{ minRows: 2, maxRows: 10 }}
                              value={editor.text}
                              disabled={busy}
                              onChange={(e) =>
                                setEditor({ id: r.runId, text: e.target.value })
                              }
                              onKeyDown={(e) => {
                                if (
                                  e.key === 'Escape' &&
                                  !e.nativeEvent.isComposing &&
                                  !busy
                                )
                                  setEditor(undefined);
                              }}
                            />
                            <Space>
                              <Button
                                shape="round"
                                disabled={busy}
                                onClick={() => setEditor(undefined)}
                              >
                                {msg('common.cancel')}
                              </Button>
                              <Button
                                shape="round"
                                type="primary"
                                loading={busy}
                                disabled={
                                  blocked ||
                                  !editor.text.trim() ||
                                  editor.text.trim() === r.prompt.trim()
                                }
                                onClick={() =>
                                  void submit(
                                    {
                                      text: editor.text,
                                      files: r.files,
                                      key: editor.key,
                                    },
                                    r,
                                  )
                                }
                              >
                                {msg('chat.resend')}
                              </Button>
                            </Space>
                          </div>
                        ) : (
                          r.prompt
                        ),
                      footer: (
                        <Space wrap size={4}>
                          {r.files.map((f) => (
                            <Button
                              type="text"
                              icon={<PaperClipOutlined />}
                              size="small"
                              key={f.id}
                              onClick={() => download(f)}
                            >
                              {f.name}
                            </Button>
                          ))}
                          {!editing && (
                            <>
                              <span className={styles.questionActions}>
                                {!!r.createdAt && (
                                  <time className={styles.stamp}>
                                    {timestamp(r.createdAt)}
                                  </time>
                                )}
                                <Typography.Text
                                  copyable={{
                                    text: r.prompt,
                                    tooltips: [msg('chat.copyPrompt'), msg('common.copied')],
                                  }}
                                />
                                {!r.directAction && (
                                  <Button
                                    type="text"
                                    size="small"
                                    title={msg('chat.edit')}
                                    aria-label={msg('chat.edit')}
                                    icon={<EditOutlined />}
                                    disabled={disableChange}
                                    onClick={() =>
                                      setEditor({ id: r.runId, text: r.prompt })
                                    }
                                  />
                                )}
                              </span>
                              <Versions
                                ids={r.versions?.questions}
                                id={r.runId}
                                label={msg('chat.prompt')}
                                select={switchBranch}
                                disabled={disableChange}
                              />
                            </>
                          )}
                        </Space>
                      ),
                    },
                    {
                      key: r.runId,
                      role: 'ai',
                      className: styles.message,
                      content: (
                        <div>
                          <Progress run={r} open={(id) => locate(true, id)} />
                          {r.text && (
                            <Suspense fallback={r.text}>
                              <Markdown text={r.text} />
                            </Suspense>
                          )}
                          {showRunStatus(r) && <small>{states[r.state]}</small>}
                          {r.incompatible && (
                            <Alert
                              type="info"
                              title={msg('chat.cardError')}
                            />
                          )}
                          {r.cards?.map((card) => renderCard(r, card, false))}
                          {r.reason && (
                            <Alert type="warning" title={r.reason} />
                          )}
                        </div>
                      ),
                      footer: (
                        <Space wrap className={styles.actions} size={4}>
                          {r.text && !running(r) && (
                            <Typography.Text
                              copyable={{
                                text: r.text,
                                tooltips: [msg('chat.copyReply'), msg('common.copied')],
                              }}
                            />
                          )}
                          {canRegenerate(r) && (
                            <Button
                              type="text"
                              size="small"
                              title={msg('chat.regenerate')}
                              aria-label={msg('chat.regenerate')}
                              icon={<ReloadOutlined />}
                              disabled={disableChange}
                              onClick={() =>
                                void submit(
                                  { text: r.prompt, files: [] },
                                  r,
                                  true,
                                )
                              }
                            />
                          )}
                          <Versions
                            ids={r.versions?.answers}
                            id={r.runId}
                            label={msg('chat.reply')}
                            select={switchBranch}
                            disabled={disableChange}
                          />
                          {!!r.repliedAt && (
                            <time className={styles.stamp}>
                              {timestamp(r.repliedAt)}
                            </time>
                          )}
                        </Space>
                      ),
                    },
                  ];
                })}
              />
            )}
          </div>
          {error && (
            <Alert
              type="warning"
              title={msg(error)}
              action={
                <Button
                  onClick={() => {
                    if (!alive.current) {
                      window.location.reload();
                      return;
                    }
                    fail('');
                    reconnect((x) => x + 1);
                    if (session.current) void load();
                  }}
                >
                  {msg('chat.refresh')}
                </Button>
              }
            />
          )}
          {pending && !busy && (
            <Alert
              type="warning"
              title={msg('chat.unknownAction')}
              action={
                <Button
                  disabled={busy || waiting || active}
                  onClick={() => act(pending)}
                >
                  {msg('chat.retry')}
                </Button>
              }
            />
          )}
          {approval && (
            <Alert
              type="warning"
              title={msg('chat.confirmation')}
              action={
                <Button onClick={() => show(approval.id)}>{msg('chat.viewChanges')}</Button>
              }
            />
          )}
          <Modal
            title={msg('chat.approve')}
            open={!!approval && review === approval.id}
            onCancel={() => show('')}
            footer={
              <Space>
                <Button onClick={() => show('')}>{msg('chat.later')}</Button>
                <Button onClick={() => decide(false)}>{msg('chat.reject')}</Button>
                <Button
                  type="primary"
                  disabled={busy || Number(approval?.expiresAt) <= Date.now()}
                  onClick={() => decide(true)}
                >
                  {msg('common.confirm')}
                </Button>
              </Space>
            }
          >
            <p>{approval?.summary}</p>
            <p>
              {msg('chat.expires', { time: new Date(Number(approval?.expiresAt)).toLocaleString(getLocale()) })}
            </p>
          </Modal>
          {uploadFailed && (
            <Alert
              type="error"
              title={msg('chat.attachmentError')}
              closable
              onClose={() => block(false)}
            />
          )}
          <div
            className={styles.composer}
            data-inline={!draft.files.length && !skills.length && !showLatest && !active}
            onCompositionStart={() => {
              composing.current = true;
            }}
            onCompositionEnd={() => {
              composing.current = false;
            }}
          >
            <Sender
              ref={sender}
              placeholder={
                skills.length
                  ? msg('chat.skillPrompt')
                  : msg('chat.placeholder')
              }
              autoSize={{ minRows: 1, maxRows: 6 }}
              readOnly={locked}
              value={draft.text}
              onChange={(text) => {
                update({ ...draft, key: undefined, text });
                setSkillsOpen(skills.length > 0 && /^\/[^\s/]*$/.test(text));
                setCursor(0);
              }}
              onKeyDown={(e) => {
                // 自定义发送按钮时 X 的默认按钮没有挂载，键盘和点击统一走同一提交入口。
                if (e.nativeEvent.isComposing || composing.current)
                  return false;
                if (
                  skillsOpen &&
                  ['ArrowUp', 'ArrowDown', 'Enter', 'Escape'].includes(e.key)
                ) {
                  e.preventDefault();
                  if (e.key === 'Escape') setSkillsOpen(false);
                  else if (matches.length) {
                    if (e.key === 'Enter') {
                      if (!e.repeat) pick(matches[cursor]);
                    } else
                      setCursor(
                        (cursor +
                          (e.key === 'ArrowDown' ? 1 : -1) +
                          matches.length) %
                          matches.length,
                      );
                  }
                  return false;
                }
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
              suffix={false}
              footer={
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
                      aria-label={msg('chat.attach')}
                      title={msg('chat.attachHint')}
                      icon={<PaperClipOutlined />}
                    />
                  </Attachments>

                  {skills.length > 0 && (
                    <Popover
                      placement={empty ? 'bottomLeft' : 'topLeft'}
                      trigger="click"
                      open={skillsOpen && !locked}
                      onOpenChange={(v) => {
                        setSkillsOpen(v);
                        setCursor(0);
                      }}
                      content={
                        <div className={styles.skills}>
                          {matches.length ? (
                            matches.map((item, i) => (
                              <button
                                type="button"
                                key={item.name}
                                data-active={cursor === i}
                                onMouseEnter={() => setCursor(i)}
                                onMouseDown={(e) => e.preventDefault()}
                                onClick={() => pick(item)}
                              >
                                <span>
                                  {item.label}
                                  <code>/{item.command}</code>
                                </span>
                                <small>{item.description}</small>
                              </button>
                            ))
                          ) : (
                            <small>{msg('chat.noSkills')}</small>
                          )}
                        </div>
                      }
                    >
                      <Button
                        type="text"
                        disabled={locked}
                        icon={<AppstoreOutlined />}
                        aria-label={msg('chat.selectSkill')}
                        onClick={() => sender.current?.focus()}
                      >
                        {msg('chat.skills')}
                      </Button>
                    </Popover>
                  )}
                  <span className={styles.spacer} />
                  {showLatest && runs.length > 0 && (
                    <Button
                      type="text"
                      aria-label={msg('chat.latest')}
                      icon={<ArrowDownOutlined />}
                      onClick={() => list.current?.scrollTo({ top: 'bottom' })}
                    />
                  )}
                  {active ? (
                    <Button
                      disabled={busy || last?.state === 'deciding'}
                      onClick={() => decide()}
                    >
                      {msg('chat.stop')}
                    </Button>
                  ) : (
                    <Button
                      shape="circle"
                      type="primary"
                      aria-label={draft.key ? msg('common.retry') : msg('chat.send')}
                      icon={
                        draft.key ? <ReloadOutlined /> : <ArrowUpOutlined />
                      }
                      disabled={locked || !draft.text.trim() || uploadFailed}
                      onClick={() => void submit()}
                    />
                  )}
                </div>
              }
            />
            {empty && skills.length > 0 && (
              <div className={styles.prompts}>
                {skills.map((item) => (
                  <button
                    type="button"
                    key={item.name}
                    disabled={locked}
                    onClick={() => pick(item)}
                  >
                    {item.name === 'read_role' ? (
                      <SafetyCertificateOutlined />
                    ) : (
                      <FormOutlined />
                    )}
                    {item.label}
                  </button>
                ))}
              </div>
            )}
          </div>
        </section>
        {desk && task && (
          <aside className={styles.desk}>
            <div>
              <header>
                <strong>{msg('chat.workspace')}</strong>
                {tasks.length > 1 && (
                  <Select
                    aria-label={msg('chat.selectTask')}
                    style={{ minWidth: 0, flex: 1 }}
                    value={task.card.id}
                    onChange={(id) => {
                      choose(id);
                      document
                        .getElementById('open-' + id)
                        ?.scrollIntoView({ block: 'nearest' });
                    }}
                    options={tasks.map(({ card, run }, i) => ({
                      value: card.id,
                      label:
                        i +
                        1 +
                        ' · ' +
                        ('name' in card.data ? card.data.name : msg('chat.draft')) +
                        ' · ' +
                        states[run.state],
                    }))}
                  />
                )}
                <Button
                  aria-label={msg('chat.close')}
                  type="text"
                  icon={<CloseOutlined />}
                  onClick={() => locate(false)}
                />
              </header>
              <div key={task.card.id}>
                {task.run.reason && (
                  <Alert type="warning" title={task.run.reason} />
                )}
                {renderCard(task.run, task.card, true)}
              </div>
            </div>
          </aside>
        )}
      </div>
    </>
  );
}
