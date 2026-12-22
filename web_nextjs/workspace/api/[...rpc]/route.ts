import { NextRequest, NextResponse } from 'next/server';
import project from '@/project.json';
import { backend } from '@/lib/backend';
export const dynamic = 'force-dynamic';
const privateHeaders = { 'Cache-Control': 'private, no-store', 'X-Robots-Tag': 'noindex' };
const reject = (status: number, message: string) =>
  NextResponse.json({ code: 'permission_denied', message }, { status, headers: privateHeaders });
// 同源代理只接受两类契约。会员凭据仅流转于 HttpOnly Cookie 和可信后端之间。
export async function POST(req: NextRequest, { params }: { params: Promise<{ rpc: string[] }> }) {
  const origin = process.env.SITE_URL || req.nextUrl.origin;
  if (
    req.headers.get('origin') !== new URL(origin).origin ||
    req.headers.get('x-ddstarter') !== 'member'
  )
    return reject(403, '请从本站重新打开会员空间');
  const [service, method, ...rest] = (await params).rpc;
  const ai = service === 'agent.v1.AgentService';
  // 微信临时授权只在小程序内完成，网站代理不转发含原始令牌的微信响应。
  const methods = ai
    ? [
        'ListAgents',
        'ListSessions',
        'GetSession',
        'CreateSession',
        'CreateRun',
        'StreamEvents',
        'CancelRun',
        'GetRun',
        'ListEvents',
      ]
    : [
        'Login',
        'Register',
        'GetProfile',
        'Logout',
        'UpdateProfile',
        'ListFiles',
        'UploadFile',
        'DownloadFile',
      ];
  if (
    !methods.includes(method) ||
    rest.length ||
    !/^[A-Z][A-Za-z]+$/.test(method) ||
    !(ai ? project.agent : service === 'member.v1.MemberService')
  )
    return reject(404, '服务未启用');
  const ct = req.headers.get('content-type') || '';
  if (!/^application\/(connect\+)?json(;|$)/.test(ct)) return reject(415, '请求格式不支持');
  const h = new Headers({
    'Accept-Language': req.headers.get('accept-language') || 'zh-CN',
    'Content-Type': ct,
    'Connect-Protocol-Version': '1',
  });
  const token = req.cookies.get('member')?.value;
  const login = !ai && ['Login', 'Register'].includes(method);
  if (token && !login) h.set('Authorization', 'Bearer ' + token);
  const url = backend() + '/api/' + (ai ? 'member/' : '') + service + '/' + method;
  const chunks: Uint8Array[] = [];
  let bytes = 0;
  if (req.body) {
    const reader = req.body.getReader();
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      bytes += value.byteLength;
      if (bytes > 2 * 1024 * 1024) {
        await reader.cancel();
        return reject(413, '请求过大');
      }
      chunks.push(value);
    }
  }
  const response = await fetch(url, {
    method: 'POST',
    headers: h,
    signal: req.signal,
    cache: 'no-store',
    redirect: 'error',
    body: Buffer.concat(chunks),
  }).catch(() => null);
  if (!response)
    return NextResponse.json(
      { code: 'unavailable', message: '会员服务暂时不可用' },
      { status: 503, headers: privateHeaders }
    );
  const opts = {
    httpOnly: true,
    sameSite: 'strict' as const,
    secure: new URL(origin).protocol === 'https:',
    path: '/',
  };
  if (login && response.ok) {
    const result = await response.json();
    if (result.baseResp?.code !== '200' || !result.token) return reject(502, '登录响应异常');
    const res = NextResponse.json(
      { profile: result.profile, expiresAt: result.expiresAt, baseResp: result.baseResp },
      { headers: privateHeaders }
    );
    res.cookies.set('member', result.token, {
      ...opts,
      expires: new Date(Number(result.expiresAt) * 1000),
    });
    return res;
  }
  // 直接透传流，不缓冲整个模型回复。过期请求不回写 Cookie，避免覆盖新设备登录。
  const res = new NextResponse(response.body, {
    status: response.status,
    headers: {
      ...privateHeaders,
      'Content-Type': response.headers.get('content-type') || 'application/json',
      'X-Accel-Buffering': 'no',
    },
  });
  for (const name of ['X-Error-Code', 'X-Trace-Id']) {
    const value = response.headers.get(name);
    if (value) res.headers.set(name, value);
  }
  if (!ai && method === 'Logout' && response.ok)
    res.cookies.set('member', '', { ...opts, maxAge: 0 });
  return res;
}
