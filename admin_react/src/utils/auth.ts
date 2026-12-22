const tokenKey = 'token';
const tokenTypeKey = 'token_type';
const expiresAtKey = 'expires_at';
const defaultTokenType = 'Bearer';

/** 将登录结果保存在当前标签页，过期时刻使用 Unix 秒。 */
export function setToken(token?: string, tokenType?: string, expiresAt?: number) {
  if (token) {
    sessionStorage.setItem(tokenKey, token);
  }
  if (tokenType) {
    sessionStorage.setItem(tokenTypeKey, tokenType);
  }
  if (expiresAt) {
    sessionStorage.setItem(expiresAtKey, expiresAt.toString());
  }
}

/** 读取当前标签页的令牌，未登录时返回空串。 */
export function getToken() {
  return sessionStorage.getItem(tokenKey) || '';
}

/** 读取授权方案，缺省使用 Bearer。 */
export function getTokenType() {
  return sessionStorage.getItem(tokenTypeKey) || defaultTokenType;
}

/** 返回令牌过期的 Unix 秒数，缺失时为 0。 */
export function getExpiresAt() {
  const exp = sessionStorage.getItem(expiresAtKey) || '0';
  return parseInt(exp);
}

/** 同时清除凭据、授权方案和过期时刻。 */
export function removeToken() {
  sessionStorage.removeItem(tokenKey);
  sessionStorage.removeItem(tokenTypeKey);
  sessionStorage.removeItem(expiresAtKey);
}

/** 未登录或登录过期时保留站内目标，主动退出和根路径使用默认首页。 */
export function loginURL({ pathname, search, hash }: Pick<Location, 'pathname' | 'search' | 'hash'>) {
  if (pathname === '/' || pathname.replace(/\/$/, '') === '/user/login') return '/user/login';
  return '/user/login?' + new URLSearchParams({ redirect: pathname + search + hash });
}
