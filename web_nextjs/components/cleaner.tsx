'use client';
import { useState } from 'react';
import { Button } from './ui/button';
const example = '产品调研\n 用户访谈\n产品调研\n\n整理反馈\n用户访谈';
// 只在用户主动导出时创建临时下载链接。
export function saveText(name: string, text: string) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }));
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
// 可编辑样例便于对比原文和结果。首行保留策略与移动端、桌面端一致。
export default function Cleaner() {
  const [text, set] = useState(example),
    [preview, toggle] = useState(false);
  const lines = text ? text.split(/\r?\n/) : [],
    cleaned = [...new Set(lines.map((x) => x.trim()).filter(Boolean))];
  return (
    <div className="rounded-3xl border border-[#d8e3d9] bg-white p-6 shadow-[0_25px_60px_-32px_#1f473e45]">
      <div className="flex gap-1 mb-4 items-center">
        {['原文', '整理结果'].map((v, i) => (
          <Button
            key={v}
            variant={preview === !!i ? 'default' : 'ghost'}
            aria-pressed={preview === !!i}
            onClick={() => toggle(!!i)}
          >
            {v}
          </Button>
        ))}
        <Button
          variant="ghost"
          className="ml-auto px-2"
          onClick={() => {
            set(text ? '' : example);
            toggle(false);
          }}
        >
          {text ? '清空' : '载入示例'}
        </Button>
      </div>
      <textarea
        aria-label={preview ? '整理结果' : '原文'}
        className="block min-h-60 w-full rounded-xl bg-[#f5f7f3] px-5 py-4 leading-8"
        placeholder="每行输入一项"
        readOnly={preview}
        value={preview ? cleaned.join('\n') : text}
        onChange={(e) => set(e.target.value)}
      />
      <div className="flex items-center gap-3 mt-5 justify-between">
        <span className="text-sm text-[#51635c]" role="status">
          {lines.length} 行 → {cleaned.length} 行
        </span>
        <Button
          disabled={!cleaned.length}
          className="bg-[#c9f381] hover:bg-[#b8eb5b] text-[#153d32]"
          onClick={() => saveText('整理结果.txt', cleaned.join('\n'))}
        >
          导出 TXT ↓
        </Button>
      </div>
    </div>
  );
}
