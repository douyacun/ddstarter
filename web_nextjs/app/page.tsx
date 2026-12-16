import Cleaner from '@/components/cleaner';
// 首页直接展示可操作的文本整理工具，脚本加载前已有可索引的产品说明。
export default function Home() {
  return (
    <main className="mx-auto max-w-6xl px-6">
      <section className="grid items-center gap-12 lg:grid-cols-[.8fr_1.2fr] pt-10 lg:pt-24 pb-20">
        <div>
          <p className="text-sm text-emerald-800 font-semibold flex items-center gap-2">
            <span className="block size-2 bg-emerald-600 rounded-full" />
            本地处理 · 无需登录
          </p>
          <h1 className="mt-7 text-5xl sm:text-6xl leading-[1.18] font-semibold tracking-tight">
            清理重复行，
            <br />
            留下有用的
            <span className="underline decoration-[#c5ef7c] decoration-8 underline-offset-4">
              内容
            </span>
            。
          </h1>
          <p className="mt-7 max-w-sm leading-8 text-[#53665f]">
            粘贴一份清单，自动去除空行、首尾空白和重复项。保留第一次出现的顺序，随时导出文本。
          </p>
        </div>
        <Cleaner />
      </section>
      <footer
        id="privacy"
        className="border-t border-[#dce4db] flex flex-wrap gap-4 py-8 text-sm text-[#51635c]"
      >
        <strong>隐私说明</strong>
        <span>此页的文本仅在当前浏览器内处理，刷新页面后清空。</span>
      </footer>
    </main>
  );
}
