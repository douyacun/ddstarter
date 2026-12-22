import { msg } from '@/i18n';
import { account, numberOf, result } from './rpc';
import { menuView } from './menu';
import { userView } from './user';

/** 请求一次性验证码编号，图片由专用 HTTP 入口返回。 */
export async function getCaptchaId() {
  return result({ captcha_id: (await account.getCaptcha({})).captchaId });
}

/** 为指定编号生成刷新地址，时间戳用于避免复用旧图。 */
export function getCaptchaImageURL(key: string) {
  return `/api/v1/captcha/image?captcha_id=${encodeURIComponent(key)}&reload=1&ts=${Date.now()}`;
}

/** 提交已加密口令和验证码，令牌有效期使用 Unix 秒。 */
export async function login(body: API.LoginForm) {
  const token = await account.login({ username: body.username, password: body.password,
    captchaId: body.captcha_id, captchaCode: body.captcha_code });
  return result({ access_token: token.accessToken, token_type: token.tokenType, expires_at: numberOf(token.expiresAt) });
}

/** 通知服务端退出，调用方仍需清除当前标签页凭据。 */
export async function logout() {
  return result(await account.logout({}));
}

/** 加载本人有效导航，保留服务端返回的树形层级。 */
export async function fetchCurrentMenus() {
  return result((await account.listCurrentMenus({})).items.map(menuView));
}

/** 提交加密的新旧口令，确认密码只参与本地校验。 */
export async function updateCurrentPassword(body: API.UpdateLoginPassword) {
  return result(await account.changePassword({ oldPassword: body.old_password, newPassword: body.new_password }));
}

/** 取得本人资料与精确操作编码，缺少账号时拒绝建立登录状态。 */
export async function getCurrentUser() {
  const { item, permissions } = await account.getCurrentUser({});
  if (!item) throw new Error(msg('errors.account'));
  return result({ ...userView(item), permissions });
}

/** 只提交本人可编辑的资料字段。 */
export async function updateCurrentUser(u: API.User) {
  return result(await account.updateCurrentUser({ name: u.name, phone: u.phone, email: u.email, remark: u.remark }));
}
