import project from '@/project.json';
// 服务端只连接配置的业务 API。禁止浏览器提供转发地址。
export function backend() {
  const u = new URL(process.env.MEMBER_API_URL || project.api || 'http://127.0.0.1:8080');
  if (
    u.username ||
    u.password ||
    u.search ||
    u.hash ||
    u.pathname !== '/' ||
    !(
      // 内网明文只允许服务端显式指向 Compose 的固定 API 服务。
      (process.env.MEMBER_API_URL === 'http://api:8080' && u.origin === 'http://api:8080') ||
      u.protocol === 'https:' ||
      (u.protocol === 'http:' && ['127.0.0.1', 'localhost'].includes(u.hostname))
    )
  )
    throw Error('会员服务地址无效');
  return u.origin;
}
