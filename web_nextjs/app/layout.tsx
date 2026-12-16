import './globals.css';
import type { Metadata } from 'next';
import project from '@/project.json';
import { buttonVariants } from '@/components/ui/button';
export const metadata: Metadata = {
  title: project.name + ' · 文本整理工具',
  description: '在浏览器内逐行去重、清理空白，预览并导出整理结果。',
  alternates: process.env.SITE_URL ? { canonical: new URL('/', process.env.SITE_URL) } : undefined,
};
// 公开外壳不读取会话，允许 CDN 缓存官网。
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN">
      <body>
        <header className="max-w-6xl mx-auto flex items-center justify-between px-6 py-6">
          <a href="/" className="flex gap-3 text-xl font-bold items-center">
            <svg aria-hidden="true" width="38" height="38" viewBox="0 0 38 38">
              <rect width="38" height="38" rx="11" fill="#143f35" />
              <path
                d="M10 11H28M10 19H22M10 27H17"
                stroke="white"
                strokeWidth="3"
                strokeLinecap="round"
              />
              <circle cx="27" cy="26" r="4" fill="#c7f76d" />
            </svg>
            {project.name}
          </a>
          <nav className="flex gap-4 items-center text-sm">
            <a href="/#privacy">隐私说明</a>
            {project.member && (
              <a href="/desk" className={buttonVariants()}>
                会员空间 ↗
              </a>
            )}
          </nav>
        </header>
        {children}
      </body>
    </html>
  );
}
