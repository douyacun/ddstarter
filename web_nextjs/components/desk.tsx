'use client';
import { createClient, ConnectError, Code } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { MemberService, type FileInfo } from '@ddstarter/proto/member/v1/member_pb';
import { AgentService, type Run } from '@ddstarter/proto/agent/v1/agent_pb';
import { useEffect, useState, useRef } from 'react';
import project from '@/project.json';
import MemberResult from './MemberResult';
import { capability } from './memberSurface';
import { Button } from './ui/button';
import { saveText } from './cleaner';
const transport = createConnectTransport({
  baseUrl: '/api',
  useBinaryFormat: false,
  interceptors: [
    (next) => async (req) => {
      req.header.set('X-DDStarter', 'member');
      const res = await next(req);
      if (!res.stream && (res.message as { baseResp?: { code: bigint } }).baseResp?.code !== BigInt(200))
        throw new ConnectError('会员响应异常', Code.DataLoss);
      return res;
    },
  ],
});
const member = createClient(MemberService, transport);
const agent = createClient(AgentService, transport);
const panel = 'rounded-2xl border border-[#dce4db] bg-white p-6 space-y-5';
type Profile = { id: string; name: string; assistant?: boolean };
// 会话切换前清除私有界面。其他标签页重新登录时也从服务端获取新身份。
function reset() {
  const ch = new BroadcastChannel('member-change');
  ch.postMessage('reload');
  ch.close();
  location.replace('/desk');
}
// 页面仅接收公开资料，登录态由同源代理保存。
export default function Desk({ profile, offline }: { profile: Profile | null; offline: boolean }) {
  const [busy, setBusy] = useState(false),
    [error, fail] = useState(''),
    [files, setFiles] = useState<FileInfo[]>([]),
    [next, page] = useState(0n);
  const pending = useRef<{ file: File; key: string } | null>(null);
  const valid = useRef(true);
  const run = async (fn: () => Promise<void>) => {
    if (busy || !valid.current) return;
    setBusy(true);
    fail('');
    try {
      await fn();
    } catch (e) {
      const err = ConnectError.from(e);
      if (profile && err.code === Code.Unauthenticated) reset();
      else fail(err.rawMessage || '操作失败，请重试');
    } finally {
      setBusy(false);
    }
  };
  const load = async (before = 0n) => {
    const res = await member.listFiles({ before });
    if (valid.current) {
      setFiles((old) => (before ? [...old, ...res.files] : res.files));
      page(res.next);
    }
  };
  useEffect(() => {
    valid.current = true;
    const clear = () => {
      valid.current = false;
      document.body.style.visibility = 'hidden';
    };
    const restore = (e: PageTransitionEvent) => {
      if (e.persisted) location.reload();
    };
    const ch = new BroadcastChannel('member-change');
    ch.onmessage = () => {
      clear();
      location.reload();
    };
    window.addEventListener('pagehide', clear);
    window.addEventListener('pageshow', restore);
    if (profile) void run(() => load());
    return () => {
      valid.current = false;
      ch.close();
      window.removeEventListener('pagehide', clear);
      window.removeEventListener('pageshow', restore);
    };
  }, []);
  const alert = error && (
    <p role="alert" className="text-red-800">
      {error}
    </p>
  );
  if (!profile)
    return (
      <main className="mx-auto max-w-md px-5 pt-14">
        <form
          className={panel}
          onSubmit={(e) => {
            e.preventDefault();
            const data = new FormData(e.currentTarget);
            const create = (e.nativeEvent as SubmitEvent).submitter?.id === 'register';
            void run(async () => {
              const input = {
                account: String(data.get('account')),
                password: String(data.get('password')),
              };
              await (create ? member.register(input) : member.login(input));
              reset();
            });
          }}
        >
          <h1 className="text-2xl font-semibold">会员空间</h1>
          <p className="text-sm text-[#53665f]">
            {offline ? '会员服务暂时不可用，请重试' : '用同一账号在不同设备上查看你的文本文件。'}
          </p>
          <label className="grid gap-2">
            账号
            <input
              name="account"
              required
              minLength={4}
              maxLength={32}
              autoComplete="username"
              placeholder="4 至 32 位字母、数字或下划线"
            />
          </label>
          <label className="grid gap-2">
            密码
            <input
              name="password"
              type="password"
              required
              minLength={8}
              autoComplete="current-password"
              placeholder="至少 8 个字符"
            />
          </label>
          {alert}
          <div className="flex gap-3">
            <Button disabled={busy}>登录</Button>
            <Button id="register" variant="outline" disabled={busy}>
              注册新会员
            </Button>
          </div>
        </form>
      </main>
    );
  return (
    <main className="mx-auto max-w-5xl px-6 space-y-6 py-10">
      <h1 className="text-3xl font-semibold">会员空间</h1>
      <div className={panel}>
        <form
          className="flex flex-wrap gap-3 items-center"
          onSubmit={(e) => {
            e.preventDefault();
            const name = String(new FormData(e.currentTarget).get('name'));
            void run(async () => {
              await member.updateProfile({ name });
              reset();
            });
          }}
        >
          <input
            name="name"
            required
            aria-label="显示名称"
            defaultValue={profile.name}
            maxLength={48}
          />
          <Button disabled={busy} variant="outline">
            保存名称
          </Button>
          {[false, true].map((allDevices) => (
            <Button
              type="button"
              key={String(allDevices)}
              disabled={busy}
              variant="ghost"
              onClick={() =>
                run(async () => {
                  await member.logout({ allDevices });
                  reset();
                })
              }
            >
              {allDevices ? '退出全部设备' : '退出本机'}
            </Button>
          ))}
        </form>
        {alert}
      </div>
      <section className={panel}>
        <h2 className="font-semibold text-xl">我的文件</h2>
        <form
          className="flex flex-wrap gap-3 items-center"
          onSubmit={(e) => {
            e.preventDefault();
            const form = e.currentTarget;
            const file = (form.elements.namedItem('file') as HTMLInputElement).files?.[0];
            if (!file || file.size > 1048576) {
              fail('请选择不超过 1 MiB 的文本文件');
              return;
            }
            if (file !== pending.current?.file)
              pending.current = { file, key: crypto.randomUUID() };
            const requestId = pending.current.key;
            void run(async () => {
              await member.uploadFile({
                requestId,
                name: file.name,
                content: new Uint8Array(await file.arrayBuffer()),
              });
              form.reset();
              pending.current = null;
              await load();
            });
          }}
        >
          <input
            aria-label="选择文本文件"
            name="file"
            type="file"
            accept=".txt,.md"
            required
            disabled={busy}
          />
          <Button disabled={busy}>上传到会员空间</Button>
        </form>
        {!files.length && !busy && <p>暂无文件，可上传 TXT 或 Markdown，最大 1 MiB。</p>}
        {files.map((f) => (
          <div
            className="flex items-center justify-between gap-3 border-t border-gray-200 pt-3"
            key={f.id}
          >
            <span className="break-all">
              {f.name} · {String(f.size)} 字节
            </span>
            <Button
              disabled={busy}
              variant="outline"
              onClick={() =>
                run(async () => {
                  const x = await member.downloadFile({ id: f.id });
                  if (valid.current)
                    saveText(
                      f.name,
                      new TextDecoder('utf-8', { ignoreBOM: true }).decode(x.content)
                    );
                })
              }
            >
              下载
            </Button>
          </div>
        ))}
        {!!next && (
          <Button disabled={busy} onClick={() => run(() => load(next))}>
            更多文件
          </Button>
        )}
      </section>
      {profile.assistant && project.agent && <Chat />}
    </main>
  );
}
// 断线时读取权威快照，再从最后序号续订。用户离页只结束订阅。
function Chat() {
  const [text, setText] = useState(''),
    [run, setRun] = useState<Run>(),
    [error, fail] = useState(''),
    [busy, loading] = useState(true),
    [retry, retryNow] = useState(0);
  const session = useRef(''),
    request = useRef(''),
    sessionKey = useRef('');
  const active = run && ['queued', 'running'].includes(run.state);
  useEffect(() => {
    const ctrl = new AbortController();
    const signal = ctrl.signal;
    (async () => {
      try {
        const rows = await agent.listSessions({}, { signal });
        if (rows.items[0]) {
          session.current = rows.items[0].sessionId;
          const s = await agent.getSession({ sessionId: session.current }, { signal });
          if (!signal.aborted) setRun(s.runs[0]);
        }
      } catch {
        if (!signal.aborted) fail('助手暂时不可用');
      } finally {
        loading(false);
      }
    })();
    return () => ctrl.abort();
  }, []);
  useEffect(() => {
    if (!run || !active) return;
    const ctrl = new AbortController(),
      signal = ctrl.signal;
    async function watch(x: Run) {
      for (let i = 0; i < 4 && !signal.aborted; i++) {
        try {
          if (i) {
            const latest = await agent.getRun({ runId: x.runId }, { signal });
            if (!latest.run || signal.aborted) return;
            x = latest.run;
            setRun(x);
            if (!['queued', 'running'].includes(x.state)) return;
          }
          for await (const { event, baseResp } of agent.streamEvents(
            { runId: x.runId, afterSequence: x.sequence },
            { signal }
          )) {
            if (signal.aborted) return;
            if (baseResp?.code !== BigInt(200)) throw new ConnectError('助手响应异常', Code.DataLoss);
            if (!event || event.runId !== x.runId || event.sequence <= x.sequence) continue;
            if (event.sequence !== x.sequence + 1n) break;
            if (event.payload.case === 'snapshot') x = event.payload.value;
            else if (event.payload.case === 'delta')
              x = { ...x, text: x.text + event.payload.value, sequence: event.sequence };
            else if (['ui', 'usage', 'artifact'].includes(event.payload.case || ''))
              x = { ...x, sequence: event.sequence };
            else break;
            setRun(x);
            if (!['queued', 'running'].includes(x.state)) return;
          }
        } catch (e) {
          if (signal.aborted) return;
          if ([Code.Unauthenticated, Code.PermissionDenied].includes(ConnectError.from(e).code)) {
            reset();
            return;
          }
        }
        await new Promise((resolve) => setTimeout(resolve, 500 * (i + 1)));
      }
      if (!signal.aborted) fail('连接已断开，请继续接收');
    }
    void watch(run);
    return () => ctrl.abort();
  }, [run?.runId, active, retry]);
  // 身份失效时立即卸载原任务，阻止后续界面继续显示私有正文。
  function denied(e: unknown) {
    if (![Code.PermissionDenied, Code.Unauthenticated].includes(ConnectError.from(e).code))
      return false;
    setRun(undefined);
    setText('');
    reset();
    return true;
  }
  async function send() {
    if (busy || active || !text.trim()) return;
    loading(true);
    fail('');
    try {
      sessionKey.current ||= crypto.randomUUID();
      if (!session.current)
        session.current = (
          await agent.createSession({ agent: 'member', requestId: sessionKey.current })
        ).item!.sessionId;
      request.current ||= crypto.randomUUID();
      const x = await agent.createRun({
        sessionId: session.current,
        prompt: text,
        ui: capability,
        requestId: request.current,
      });
      setRun(x.run);
      request.current = '';
      setText('');
    } catch (e) {
      if (!denied(e)) fail('暂时无法发送，请原样重试');
    } finally {
      loading(false);
    }
  }
  return (
    <section className={panel}>
      <h2 className="font-semibold text-xl">文本助手</h2>
      <p>仅发送输入框中的内容给 DeepSeek，不会自动读取会员文件。</p>
      {run && (
        <article className="whitespace-pre-wrap break-words">
          <strong>{run.prompt}</strong>
          <p>{run.text || run.reason || (active ? '正在生成…' : '已停止')}</p>
          {/* member-surface */}
          <MemberResult
            key={run.runId}
            run={run}
            canUse={!busy && !text}
            useDraft={(v) => {
              request.current = '';
              setText(v);
            }}
            onError={denied}
            load={async (runId, after) =>
              (await agent.listEvents({ runId, afterSequence: BigInt(after) })).events.map(
                ({ runId, sequence, payload }) => ({
                  runId,
                  sequence,
                  ui: payload.case === 'ui' ? payload.value : undefined,
                  snapshot: payload.case === 'snapshot' ? payload.value : undefined,
                })
              )
            }
          />
          {/* /member-surface */}
        </article>
      )}
      {error && (
        <p role="alert">
          {error}
          {active && (
            <Button
              onClick={() => {
                fail('');
                retryNow((x) => x + 1);
              }}
            >
              继续接收
            </Button>
          )}
        </p>
      )}
      <textarea
        aria-label="消息"
        className="border rounded-xl p-3 w-full"
        value={text}
        disabled={busy || !!active}
        onChange={(e) => {
          request.current = '';
          setText(e.target.value);
        }}
      />
      {active ? (
        <Button
          onClick={() =>
            agent
              .cancelRun({ runId: run.runId })
              .then((x) => setRun(x.run))
              .catch((e) => {
                if (!denied(e)) fail('请核对任务状态');
              })
          }
        >
          停止
        </Button>
      ) : (
        <Button disabled={busy || !text.trim()} onClick={send}>
          发送
        </Button>
      )}
    </section>
  );
}
