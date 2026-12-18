'use client';
import { useState, useEffect, useRef } from 'react';
import { counts, cursor, readSurface, type Frame, type ResultRun } from './memberSurface';

type Props = {
  run: ResultRun;
  load: (id: string, after: number) => Promise<Frame[]>;
  onError: (error: unknown) => boolean;
  useDraft: (value: string) => void;
  canUse: boolean;
};

/** 由宿主按运行编号挂载。切换模式不重建订阅，草稿留在内存，写回输入框须本人点击。 */
export default function MemberResult({ run, load, onError, useDraft, canUse }: Props) {
  const [desk, open] = useState(false),
    [draft, edit] = useState(run.text || ''),
    [retry, refresh] = useState(0);
  const [status, set] = useState<'loading' | 'ready' | 'plain' | 'offline'>('loading');
  const entry = useRef<HTMLButtonElement>(null),
    editor = useRef<HTMLTextAreaElement>(null);
  const focus = useRef(false);
  const after = cursor(run);
  useEffect(() => {
    if (after === undefined) return;
    let live = true;
    set('loading');
    load(run.runId!, after)
      .then((events) => {
        if (!live) return;
        const result = readSurface(run, events, (raw) =>
          typeof raw === 'string'
            ? atob(raw)
            : new TextDecoder('utf-8', { fatal: true }).decode(raw)
        );
        if (result) edit(run.text!);
        set(result ? 'ready' : 'plain');
      })
      .catch((e) => {
        if (live && !onError(e)) set('offline');
      });
    return () => {
      live = false;
    };
  }, [run.runId, after, retry]);
  useEffect(() => {
    if (focus.current) (desk ? editor : entry).current?.focus();
    focus.current = false;
  }, [desk]);
  useEffect(() => {
    if (!desk && draft === run.text) return;
    if (draft === run.text || status !== 'ready') return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = true;
    };
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [draft, run.text, status, desk]);
  if (after === undefined || status === 'plain') return null;
  if (status === 'loading') return <small role="status">正在恢复工作台…</small>;
  if (status === 'offline')
    return (
      <button
        type="button"
        className="border rounded-lg px-4 py-2"
        onClick={() => refresh((x) => x + 1)}
      >
        工作台连接中断，重新加载
      </button>
    );
  const { characters, lines } = counts(draft);
  const button = 'border border-[#b9ccc1] rounded-xl px-4 py-2 cursor-pointer disabled:opacity-50';
  function switchMode(next: boolean) {
    focus.current = true;
    open(next);
  }
  return (
    <section
      aria-label="文本工作台"
      style={{
        marginTop: 16,
        padding: 16,
        borderRadius: 14,
        background: '#f1f6f2',
        display: 'grid',
        gap: 12,
      }}
    >
      <header
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          flexWrap: 'wrap',
          gap: 10,
        }}
      >
        <strong>{desk ? '工作台' : '文本结果'}</strong>
        <small>
          {characters} 字符 · {lines} 行{draft !== run.text ? ' · 已编辑' : ''}
        </small>
      </header>
      {desk && (
        <>
          <label>
            本地草稿
            <textarea
              ref={editor}
              style={{
                display: 'block',
                width: '100%',
                minHeight: '34vh',
                background: 'white',
                padding: 14,
                borderRadius: 10,
                marginTop: 8,
              }}
              value={draft}
              onChange={(e) => edit(e.target.value)}
            />
          </label>
          <small>
            离开页面后草稿会清除。
            {!canUse
              ? '请先清空输入框。'
              : draft.length > 3000
              ? '带回对话前请缩短至 3000 字符以内。'
              : '带回对话后由你决定是否发送。'}
          </small>
        </>
      )}
      <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
        <button
          ref={entry}
          type="button"
          className={button}
          aria-expanded={desk}
          onClick={() => switchMode(!desk)}
        >
          {desk ? '返回对话' : '在工作台打开'}
        </button>
        {desk && (
          <button
            type="button"
            className={button}
            disabled={!canUse || !draft.trim() || draft.length > 3000}
            onClick={() => {
              useDraft(draft);
              switchMode(false);
            }}
          >
            带回对话
          </button>
        )}
      </div>
    </section>
  );
}
