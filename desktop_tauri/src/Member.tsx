import { invoke } from '@tauri-apps/api/core';
import { useState, useRef, useEffect } from 'react';
import MemberResult from './MemberResult';
import { capability } from './memberSurface';
import project from '../project.json';

type Run = {
  runId: string;
  state: string;
  sequence?: string;
  ui?: { version?: string; catalogId?: string };
  text?: string;
  reason?: string;
};
type FileInfo = { id: string; name: string };
type Response = {
  profile?: { assistant?: boolean };
  files?: FileInfo[];
  content?: string;
  item?: { sessionId: string };
  run?: Run;
  items?: { sessionId: string }[];
  runs?: Run[];
  events?: {
    runId?: string;
    sequence?: string;
    ui?: { payload?: string; toolName?: string };
    snapshot?: Run;
  }[];
};
// 每次调用都经过 Rust 侧白名单。会员文本与本地文件工作区始终分开。
const call = (method: string, body: object = {}) => invoke<Response>('request', { method, body, locale: navigator.language });
/** 会员云端独立维护文本和草稿，不读取原生工作区的文件或预览。 */
export default function Member() {
  const [user, setUser] = useState(''),
    [password, setPassword] = useState(''),
    [profile, login] = useState<Response['profile']>();
  const [busy, wait] = useState(false),
    [message, tell] = useState(''),
    [files, list] = useState<FileInfo[]>([]),
    [text, edit] = useState('');
  const [run, show] = useState<Run>(),
    [sending, send] = useState(false);
  const session = useRef(''),
    sessionKey = useRef(''),
    request = useRef(''),
    upload = useRef('');
  const active = run && ['running', 'queued'].includes(run.state);
  function reset() {
    login(undefined);
    list([]);
    edit('');
    show(undefined);
    send(false);
    sessionKey.current = '';
    session.current = request.current = upload.current = '';
    setPassword('');
  }
  function denied(e: unknown) {
    if (!['登录已失效，请重新登录', '助手权限已变化'].includes(String(e))) return false;
    reset();
    tell(String(e));
    return true;
  }
  async function action(fn: () => Promise<void>) {
    wait(true);
    tell('');
    try {
      await fn();
    } catch (e) {
      denied(e);
      tell(String(e));
    } finally {
      wait(false);
    }
  }
  async function refresh() {
    list((await call('ListFiles')).files || []);
  }
  async function auth(method: string) {
    const data = await call(method, { account: user, password });
    setPassword('');
    const me = data.profile || (await call('GetProfile')).profile;
    login(me);
    await refresh();
    if (project.agent && me?.assistant) {
      session.current = (await call('ListSessions')).items?.[0]?.sessionId || '';
      if (session.current) {
        const current = (await call('GetSession', { sessionId: session.current })).runs?.[0];
        show(current);
        send(true);
      }
    }
  }
  function change(value: string) {
    edit(value);
    upload.current = request.current = '';
  }
  async function save() {
    const bytes = new TextEncoder().encode(text);
    if (bytes.length > 1048576) throw Error('文本超过 1 MiB');
    let raw = '';
    for (const b of bytes) raw += String.fromCharCode(b);
    upload.current ||= crypto.randomUUID();
    await call('UploadFile', {
      name: '整理记录.txt',
      content: btoa(raw),
      requestId: upload.current,
    });
    change('');
    tell('已保存');
    await refresh();
  }
  // 弱网重试复用请求编号。轮询单次运行快照，退出和切换任务后忽略旧响应。
  async function ask() {
    session.current ||= (
      await call('CreateSession', {
        agent: 'member',
        requestId: (sessionKey.current ||= crypto.randomUUID()),
      })
    ).item!.sessionId;
    request.current ||= crypto.randomUUID();
    show(
      (
        await call('CreateRun', {
          sessionId: session.current,
          requestId: request.current,
          prompt: text,
          ui: capability,
        })
      ).run
    );
    change('');
    send(true);
  }
  useEffect(() => {
    if (!active || !sending || !run || busy) return;
    let stale = false;
    const timer = setTimeout(
      () =>
        call('GetRun', { runId: run.runId })
          .then((r) => {
            if (!stale) show(r.run);
          })
          .catch((e) => {
            if (!stale) {
              send(false);
              if (!denied(e)) tell('连接中断，请重试');
            }
          }),
      850
    );
    return () => {
      stale = true;
      clearTimeout(timer);
    };
  }, [run, active, sending, busy]);
  return (
    <>
      <h1>会员空间</h1>
      <p>仅处理你在此输入或从会员空间打开的文本。</p>
      <fieldset disabled={busy} style={{ border: 0, padding: 0 }}>
        {!profile ? (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              action(() => auth('Login'));
            }}
          >
            <footer>
              <input
                required
                aria-label="账号"
                placeholder="账号"
                value={user}
                onChange={(e) => setUser(e.target.value)}
              />
              <input
                required
                aria-label="密码"
                placeholder="密码"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </footer>
            <footer>
              <button>登录</button>
              <button
                type="button"
                disabled={!user || !password}
                onClick={() => action(() => auth('Register'))}
              >
                注册
              </button>
            </footer>
          </form>
        ) : (
          <>
            <footer>
              <strong>{user}</strong>
              <button onClick={() => action(refresh)}>刷新文件</button>
              <button
                onClick={() =>
                  action(async () => {
                    try {
                      await call('Logout');
                    } finally {
                      reset();
                    }
                  })
                }
              >
                退出
              </button>
            </footer>
            {files.map((f) => (
              <button
                key={f.id}
                disabled={!!text}
                onClick={() =>
                  action(async () => {
                    const r = await call('DownloadFile', { id: f.id });
                    change(
                      new TextDecoder().decode(
                        Uint8Array.from(atob(r.content || ''), (c) => c.charCodeAt(0))
                      )
                    );
                  })
                }
              >
                {f.name} · {f.id}
              </button>
            ))}
            <textarea
              aria-label="会员文本"
              placeholder="在这里输入文本，清空后可打开其他文件"
              value={text}
              onChange={(e) => change(e.target.value)}
            />
            <footer>
              <button disabled={!text.trim()} onClick={() => action(save)}>
                存为会员文件
              </button>
              {project.agent &&
                profile.assistant &&
                (!active ? (
                  <button disabled={!text.trim() || text.length > 3000} onClick={() => action(ask)}>
                    发送给 DeepSeek
                  </button>
                ) : (
                  <>
                    <button
                      onClick={() =>
                        action(async () => {
                          show((await call('CancelRun', { runId: run.runId })).run);
                        })
                      }
                    >
                      停止生成
                    </button>
                    {!sending && (
                      <button
                        onClick={() => {
                          tell('');
                          send(true);
                        }}
                      >
                        重新连接
                      </button>
                    )}
                  </>
                ))}
            </footer>
            {run && (
              <article>
                <pre>{run.text || run.reason || (active ? '生成中…' : '已结束')}</pre>
                {/* member-surface */}
                <MemberResult
                  key={run.runId}
                  run={run}
                  canUse={!busy && !text}
                  useDraft={change}
                  onError={denied}
                  load={async (runId, after) =>
                    (await call('ListEvents', { runId, afterSequence: String(after) })).events ?? []
                  }
                />
                {/* /member-surface */}
              </article>
            )}
          </>
        )}
      </fieldset>
      <p role="status">{busy ? '处理中…' : message}</p>
    </>
  );
}
