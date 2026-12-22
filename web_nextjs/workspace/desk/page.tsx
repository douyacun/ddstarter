import { cookies, headers } from 'next/headers';
import { backend } from '@/lib/backend';
import Desk from '@/components/desk';
export const dynamic = 'force-dynamic';
export const metadata = { title: '会员空间', robots: { index: false, follow: false } };
// SSR 每次重新核验本人资料，禁止构建期或请求间复用用户快照。
export default async function Page() {
  const token = (await cookies()).get('member')?.value;
  const res = token
    ? await fetch(backend() + '/api/member.v1.MemberService/GetProfile', {
        method: 'POST',
        headers: {
          Authorization: 'Bearer ' + token,
          'Content-Type': 'application/json',
          'Accept-Language': (await headers()).get('accept-language') || 'zh-CN',
        },
        body: '{}',
        cache: 'no-store',
        redirect: 'error',
      }).catch(() => null)
    : null;
  const result = res?.ok ? await res.json() : null;
  const profile = result?.baseResp?.code === '200' ? result.profile : null;
  return <Desk key={profile?.id || 'public'} profile={profile} offline={!!token && !res} />;
}
