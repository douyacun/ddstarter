import { createRoot } from 'react-dom/client';
import { lazy, Suspense, useState } from 'react';
import { Channel, invoke } from '@tauri-apps/api/core';
import project from '../project.json';
import './style.css';

type Preview = { name: string; id: number; lines: number; kept: number; preview: string };
// 离线项目不包含会员代码，避免构建时解析未选择的模块。
const members = import.meta.glob<{ default: () => React.JSX.Element }>('./Member.tsx');
const Member = project.member ? lazy(members['./Member.tsx']) : null;

function App() {
  const [result, setResult] = useState<Preview>(),
    [busy, setBusy] = useState(''),
    [notice, tell] = useState(''),
    [cloud, toggle] = useState(false);
  // 对话框取消与导出成功分开处理。界面只持有预览和 Rust 返回的任务编号。
  async function process() {
    const progress = new Channel<number>();
    progress.onmessage = (n) => tell('正在整理，已读取 ' + n + ' 行');
    setBusy('read');
    tell('请选择文件');
    try {
      const next = await invoke<Preview | null>('process_file', { progress });
      if (next) setResult(next);
      tell(next ? '整理完成' : '已取消选择');
    } catch (e) {
      setResult(undefined);
      tell(String(e));
    } finally {
      setBusy('');
    }
  }
  async function save() {
    setBusy('save');
    tell('请选择新文件位置');
    try {
      tell(
        (await invoke<boolean>('export_result', { id: result?.id }))
          ? '已保存到新文件'
          : '已取消导出'
      );
    } catch (e) {
      tell(String(e));
    } finally {
      setBusy('');
    }
  }
  return (
    <main>
      <header>
        <b>
          <i aria-hidden="true">≡</i>
          {project.name}
        </b>
        {Member && (
          <button disabled={!!busy} onClick={() => toggle(!cloud)}>
            {cloud ? '本地整理' : '会员空间'}
          </button>
        )}
      </header>
      <section hidden={cloud}>
        <h1>按行去重</h1>
        <p>去掉首尾空白和空行，按首次出现的顺序保留内容。文件仅在本机处理。</p>
        <article>
          {result ? (
            <>
              <strong>{result.name}</strong>
              <p>
                共 {result.lines} 行 · 保留 {result.kept} 行 · 预览前 3,000 个字符
              </p>
              <pre tabIndex={0}>{result.preview}</pre>
            </>
          ) : (
            <div className="empty">
              <div aria-hidden="true">≡</div>
              <strong>选择一份文本开始整理</strong>
              <p>UTF-8 文本 · 最大 8 MiB · 最多 20 万行</p>
            </div>
          )}
        </article>
        <footer>
          <button disabled={!!busy} onClick={process}>
            {result ? '重新选择' : '选择文件'}
          </button>
          {busy === 'read' ? (
            <button onClick={() => invoke('cancel').catch((e) => tell(String(e)))}>取消处理</button>
          ) : (
            <button disabled={!!busy || !result} onClick={save}>
              导出新文件
            </button>
          )}
          <span role="status">{notice}</span>
        </footer>
      </section>
      {Member && (
        <section hidden={!cloud}>
          <Suspense fallback="正在加载会员空间…">
            <Member />
          </Suspense>
        </section>
      )}
    </main>
  );
}
createRoot(document.getElementById('root')!).render(<App />);
