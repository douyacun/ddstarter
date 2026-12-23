import project from '../project.json';
import type { Calls } from '@ddstarter/proto/mobile';
let token = '',
  generation = 0;
// 设备凭据只放进程内存。换号后迟到的结果不能重建旧身份。
export function changeSession(value = '') {
  generation++;
  token = value;
}
export const loggedIn = () => !!token;
export const epoch = () => generation;
export const endpoint = (import.meta.env.VITE_API_URL || project.api || '').replace(/\/$/, '');
// 同一方法表约束输入和输出，只运行 JSON 请求，int64 始终为十进制字符串。
export async function call<K extends keyof Calls>(
  name: K,
  data: Calls[K][0]
): Promise<Calls[K][1]> {
  const before = generation;
  if (!endpoint) throw Error('请先配置会员服务地址');
  const r = await uni.request({
    url: endpoint + '/api/' + (name.startsWith('agent.') ? 'member/' : '') + name,
    method: 'POST',
    data: JSON.stringify(data),
    timeout: 15000,
    header: {
      'content-type': 'application/json',
      'Connect-Protocol-Version': '1',
      'Accept-Language': uni.getLocale(),
      ...(token ? { Authorization: 'Bearer ' + token } : {}),
    },
  });
  if (before !== generation) throw Error('登录身份已更换');
  if (r.statusCode === 401 || (r.statusCode === 403 && name.startsWith('agent.'))) {
    changeSession();
    throw Error('登录或助手权限已变化，请返回会员空间重新登录');
  }
  if (r.statusCode !== 200 || !r.data || typeof r.data !== 'object')
    throw Error((r.data as { message?: string })?.message || '请求失败，请重试');
  const result = r.data as Calls[K][1];
  if (result.baseResp?.code !== '200') throw Error('响应缺少有效的公共结果');
  return result;
}
// 请求编号仅用于提交去重，不充当身份凭据。
export const key = () => Date.now().toString(36) + '_' + Math.random().toString(36).slice(2);
// 微信临时凭证不写入缓存，不向 App 引入微信登录插件。
export async function wxCode() {
  // #ifdef MP-WEIXIN
  const r = await uni.login({ provider: 'weixin' });
  if (r.code) return r.code;
  // #endif
  throw Error('未获取微信授权');
}
// 使用系统 Base64 与显式 UTF-8 转换，兼容没有 TextEncoder 的运行时。
export function encodeText(text: string) {
  const data = encodeURIComponent(text).replace(/%([A-F0-9]{2})/g, (_, h) =>
    String.fromCharCode(parseInt(h, 16))
  );
  return uni.arrayBufferToBase64(Uint8Array.from(data, (c) => c.charCodeAt(0)).buffer);
}
export function decodeText(data: string) {
  const b = new Uint8Array(uni.base64ToArrayBuffer(data));
  return decodeURIComponent(Array.from(b, (n) => '%' + n.toString(16).padStart(2, '0')).join(''));
}
