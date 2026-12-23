import { msg, type MessageKey } from '@/i18n';
import {
  createContext,
  Fragment,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { history, useIntl, useLocation, type RunTimeLayoutConfig } from '@umijs/max';
import { Button, Dropdown, Input, Modal, Spin, Alert } from 'antd';
import {
  PlusOutlined,
  SearchOutlined,
  DownOutlined,
  RightOutlined,
  EditOutlined,
  DeleteOutlined,
  MoreOutlined,
} from '@ant-design/icons';
import { createClient } from '@connectrpc/connect';
import {
  AgentService,
  type Conversation,
  type FileRef,
} from '@ddstarter/proto/agent/v1/agent_pb';
import { transport } from '@/services/system/rpc';
import { getToken } from '@/utils/auth';
import type { Submission } from './surface';
import styles from './Navigation.less';

/** 侧栏与聊天页共用同一套鉴权和协议。 */
export const api = createClient(AgentService, transport);
export type LocalTask = {
  branch?: string;
  edits: Record<string, Set<string>>;
  pending?: Submission;
};
export type Draft = { text: string; files: FileRef[]; key?: string };

function group(created: bigint) {
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  if (Number(created) >= +today) return msg('chat.today');
  today.setDate(today.getDate() - 1);
  if (Number(created) >= +today) return msg('chat.yesterday');
  today.setDate(today.getDate() - 5);
  return Number(created) >= +today ? msg('chat.week') : msg('chat.older');
}

function initial(scope: string, user?: API.User) {
  const saved = window.history.state?.assistant;
  const restore = user?.permissions?.includes('agent.assistant.use') &&
    saved?.userId === user.id && history.location.pathname.replace(/\/$/, '') === '/assistant';
  return {
    scope,
    sid: restore ? String(saved.sid) : '',
    agent: restore ? String(saved.agent) : '',
    view: 0,
    revision: 0,
    creating: false,
    drafts: new Map<string, Draft>(),
    local: new Map<string, LocalTask>(),
  };
}

// 首次加载只恢复本账号的会话定位，换号或撤权后丢弃旧草稿和迟到响应。
function useAssistantNavigation(user?: API.User) {
  const scope = JSON.stringify([user?.id, user?.permissions]);
  const [state, set] = useState(() => initial(scope, user));
  if (state.scope !== scope) set(initial(scope));
  // 只更新当前浏览记录，不把消息、草稿或凭据写入地址或存储。
  const inChat = history.location.pathname.replace(/\/$/, '') === '/assistant';
  useEffect(() => {
    if (!inChat || state.scope !== scope) return;
    const assistant = state.sid ? { userId: user?.id, sid: state.sid, agent: state.agent } : null;
    window.history.replaceState({ ...window.history.state, assistant }, '');
  }, [inChat, scope, state.scope, state.sid, state.agent, user?.id]);

  function update(
    patch: Partial<Pick<typeof state, 'sid' | 'agent' | 'view' | 'creating'>>,
  ) {
    set((prev) =>
      prev.drafts === state.drafts ? { ...prev, ...patch } : prev,
    );
  }
  function refresh() {
    set((prev) =>
      prev.drafts === state.drafts
        ? { ...prev, revision: prev.revision + 1 }
        : prev,
    );
  }
  function navigate(sid = '', agent = state.agent) {
    if (state.creating) return;
    if (!sid && !state.sid) state.drafts.delete('');
    if (!sid || state.sid !== sid) update({ sid, agent, view: state.view + 1 });
    if (history.location.pathname.replace(/\/$/, '') !== '/assistant')
      history.push('/assistant');
  }
  return { ...state, update, refresh, navigate };
}

type Navigation = ReturnType<typeof useAssistantNavigation>;
export const AssistantContext = createContext<Navigation | null>(null);

/** 业务菜单保留 ProLayout 的路由和权限过滤，历史列表单独分页、滚动。 */
function AssistantNavigation({
  nav,
  children,
  collapsed,
  close,
}: {
  nav: Navigation;
  children: ReactNode;
  collapsed?: boolean;
  close: () => void;
}) {
  useIntl();
  const { sid, creating, revision, refresh } = nav;
  const active = useLocation().pathname.replace(/\/$/, '') === '/assistant';
  const [expanded, expand] = useState(true);
  function navigate(id = '', name = nav.agent) {
    if (!id) closeSearch();
    nav.navigate(id, name);
    close();
  }
  const [items, setItems] = useState<Conversation[]>([]);
  const [next, page] = useState(0n);
  const [query, search] = useState<string>();
  const keyword = query ?? '';
  function closeSearch() {
    if (keyword) page(0n);
    search(undefined);
  }
  const [busy, loading] = useState(false);
  const [error, fail] = useState(false);
  const [edit, setEdit] = useState<{ item: Conversation; deleted: boolean }>();
  const [title, setTitle] = useState('');
  const [saving, save] = useState(false);
  const [problem, warn] = useState<MessageKey | ''>('');
  const seq = useRef(0),
    token = useRef(getToken());
  const load = async (before = 0n) => {
    const id = ++seq.current;
    loading(true);
    fail(false);
    try {
      const c = await api.listSessions({ before, keyword });
      if (id !== seq.current || token.current !== getToken()) return;
      setItems((old) => (before ? [...old, ...c.items] : c.items));
      page(c.next);
    } catch {
      if (id === seq.current) fail(true);
    } finally {
      if (id === seq.current) loading(false);
    }
  };
  useEffect(() => {
    if (!expanded || collapsed) return;
    const timer = setTimeout(() => void load(), keyword ? 240 : 0);
    return () => {
      clearTimeout(timer);
      seq.current++;
    };
  }, [keyword, revision, expanded, collapsed]);
  async function change() {
    if (!edit || saving) return;
    const { item, deleted } = edit;
    const sessionId = item.sessionId;
    save(true);
    try {
      await api.updateSession({
        sessionId,
        title: deleted ? '' : title.trim(),
        expectedTitle: item.title,
        deleted,
      });
      if (token.current !== getToken()) return;
      if (deleted) {
        nav.local.delete(sessionId);
        nav.drafts.delete(sessionId);
        if (sessionId === sid) nav.update({ sid: '', view: nav.view + 1 });
      }
      setEdit(undefined);
      refresh();
    } catch {
      refresh();
      warn(
        deleted
          ? 'chat.deleteFailed'
          : 'chat.renameFailed',
      );
    } finally {
      save(false);
    }
  }

  return (
    <div className={styles.sidebar} data-collapsed={!!collapsed}>
      <div className={styles.menu}>{children}</div>
      <div className={styles.heading}>
        {!collapsed && (
          <>
            <button
              type="button"
              className={styles.toggle}
              onClick={() => {
                if (expanded) closeSearch();
                expand(!expanded);
              }}
              aria-expanded={expanded}
            >
              {msg('chat.history')}{expanded ? <DownOutlined /> : <RightOutlined />}
            </button>
            <Button
              type="text"
              icon={<SearchOutlined />}
              title={query === undefined ? msg('chat.search') : msg('chat.closeSearch')}
              aria-label={msg('chat.search')}
              aria-expanded={query !== undefined}
              onClick={() => {
                if (query !== undefined) return closeSearch();
                expand(true);
                search('');
              }}
            />
          </>
        )}
        <Button
          type="text"
          icon={<PlusOutlined />}
          title={msg('chat.new')}
          aria-label={msg('chat.new')}
          disabled={creating}
          onClick={() => navigate()}
        />
      </div>
      {!collapsed && (
        <>
          {query !== undefined && (
            <Input
              autoFocus
              variant="borderless"
              prefix={<SearchOutlined />}
              placeholder={msg('chat.search')}
              value={query}
              maxLength={128}
              allowClear
              onKeyDown={(e) => {
                if (e.key === 'Escape' && !e.nativeEvent.isComposing)
                  closeSearch();
              }}
              onChange={(e) => {
                search(e.target.value);
                page(0n);
              }}
            />
          )}
          {expanded && (
            <div className={styles.history}>
              {error && (
                <Alert
                  type="warning"
                  title={msg('chat.loadHistory')}
                  action={
                    <Button size="small" onClick={refresh}>
                      {msg('common.retry')}
                    </Button>
                  }
                />
              )}
              {items.map((item, i) => {
                const label = group(item.createdAt);
                return (
                  <Fragment key={item.sessionId}>
                    {(!i || label !== group(items[i - 1].createdAt)) && (
                      <small>{label}</small>
                    )}
                    <div
                      className={styles.row}
                      data-active={active && sid === item.sessionId}
                    >
                      <button
                        type="button"
                        title={item.title}
                        disabled={creating}
                        onClick={() => navigate(item.sessionId, item.agent)}
                      >
                        {item.title}
                      </button>
                      <Dropdown
                        trigger={['click']}
                        menu={{
                          items: [
                            {
                              key: 'rename',
                              label: msg('chat.rename'),
                              icon: <EditOutlined />,
                            },
                            {
                              key: 'delete',
                              label: msg('common.delete'),
                              danger: true,
                              icon: <DeleteOutlined />,
                            },
                          ],
                          onClick: ({ key }) => {
                            warn('');
                            setTitle(item.title);
                            setEdit({ item, deleted: key === 'delete' });
                          },
                        }}
                      >
                        <Button
                          type="text"
                          size="small"
                          disabled={creating}
                          aria-label={msg('chat.actions')}
                          icon={<MoreOutlined />}
                        />
                      </Dropdown>
                    </div>
                  </Fragment>
                );
              })}
              {busy ? (
                <Spin />
              ) : next ? (
                <Button type="text" onClick={() => void load(next)}>
                  {msg('chat.more')}
                </Button>
              ) : !items.length && !error ? (
                <small>{keyword ? msg('chat.noMatch') : msg('chat.empty')}</small>
              ) : null}
            </div>
          )}
        </>
      )}
      <Modal
        title={edit?.deleted ? msg('chat.delete') : msg('chat.renameTitle')}
        open={!!edit}
        onCancel={() => setEdit(undefined)}
        confirmLoading={saving}
        okText={edit?.deleted ? msg('common.delete') : msg('common.save')}
        okButtonProps={{
          danger: edit?.deleted,
          disabled: !edit?.deleted && !title.trim(),
        }}
        onOk={change}
      >
        {edit?.deleted ? (
          <p>{msg('chat.deleteHint', { title: edit.item.title })}</p>
        ) : (
          <Input
            value={title}
            maxLength={128}
            onChange={(e) => setTitle(e.target.value)}
            onPressEnter={() => title.trim() && change()}
          />
        )}
        {problem && <Alert type="error" title={msg(problem)} />}
      </Modal>
    </div>
  );
}

/** 仅选中助手时接入侧栏。配置入口沿用业务菜单，启用后改用新对话和历史列表。 */
export function useAssistantLayout(user?: API.User): ReturnType<RunTimeLayoutConfig> {
  const nav = useAssistantNavigation(user);
  const enabled = user?.permissions?.includes('agent.assistant.use');
  const chat = history.location.pathname.replace(/\/$/, '') === '/assistant';
  return {
    layout: 'side',
    actionsRender: props => props.isMobile && enabled ? [
      <Button key="new" type="text" aria-label={msg('chat.new')} icon={<PlusOutlined />}
        disabled={nav.creating} onClick={() => nav.navigate()} />,
    ] : [],
    contentStyle: chat && enabled ? { padding: 0, margin: 0 } : undefined,
    menuDataRender: items => enabled ? items.filter(item => item.path !== '/assistant') : items,
    menuContentRender: (props, menu) => enabled ? (
      <AssistantNavigation key={nav.scope} nav={nav}
        collapsed={props.collapsed} close={() => { if (props.isMobile) props.onCollapse?.(true); }}>
        {menu}
      </AssistantNavigation>
    ) : menu,
    childrenRender: children => <AssistantContext.Provider value={nav}>{children}</AssistantContext.Provider>,
  };
}
