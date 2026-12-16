export const dynamic = 'force-static';
// 不索引任何登录后页面。
export default function robots() {
  return { rules: { userAgent: '*', allow: '/', disallow: ['/desk', '/api/'] } };
}
