// 静态托管也提供独立的 404 页面。
export default function NotFound() {
  return (
    <main className="px-6 py-24 text-center">
      <h1 className="text-3xl mb-6">404 · 页面不存在</h1>
      <a href="/" className="underline">
        返回首页
      </a>
    </main>
  );
}
