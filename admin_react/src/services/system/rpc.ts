import { Code, ConnectError, createClient, type Interceptor } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { message } from 'antd';
import { AccountService, MenuService, RoleService, UserService } from '@/gen/system/v1/system_pb';
import { getToken, removeToken } from '@/utils/auth';

// 使用同源代理。拒绝或冲突只反馈一次，尤其不能自动重试已发生的写入。
const session: Interceptor = next => async req => {
  const token = getToken();
  if (token) req.header.set('Authorization', 'Bearer ' + token);
  try {
    return await next(req);
  } catch (cause) {
    const error = ConnectError.from(cause);
    if (req.signal?.aborted) throw error;
    if (error.code === Code.Unauthenticated && token && token === getToken()) {
      removeToken();
      if (window.location.pathname !== '/user/login') window.location.assign('/user/login');
    }
    // 刷新本身失败时不再次触发刷新。
    if (error.code === Code.PermissionDenied && token && token === getToken()
      && req.service.typeName !== AccountService.typeName) {
      window.dispatchEvent(new Event('ddstarter:permissions'));
    }
    if (['ROLE_VERSION_CONFLICT', 'ROLE_CODE_EXISTS'].includes(error.rawMessage)) {
      throw Object.assign(error, { response: { data: { errorName: error.rawMessage } } });
    }
    message.error(error.code === Code.Unavailable ? '服务暂时不可用，请稍后再试' : error.rawMessage);
    throw error;
  }
};
export const transport = createConnectTransport({ baseUrl: '/api', interceptors: [session] });
export const account = createClient(AccountService, transport);
export const menus = createClient(MenuService, transport);
export const users = createClient(UserService, transport);
export const roles = createClient(RoleService, transport);

// ProTable 表单仍使用 number。拒绝不安全的转换，防止将一条记录的操作提交给另一条。
export function numberOf(value: bigint): number {
  const n = Number(value);
  if (!Number.isSafeInteger(n)) throw new Error('编号超出页面可表示范围');
  return n;
}

/** 转为协议的 int64，缺省按零处理，拒绝已经丢失精度的数字。 */
export function id(value: string | number | undefined): bigint {
  if (typeof value === 'number' && !Number.isSafeInteger(value)) throw new Error('无效编号');
  return BigInt(value ?? 0);
}

/** 将成功的 RPC 结果适配为列表或表单结构，缺失总数保持未定义。 */
export function result<T>(data: T, total?: bigint) {
  return { success: true, data, total: total === undefined ? undefined : numberOf(total) };
}

/** 透传已提交但策略刷新待恢复的状态。 */
export function saved(data: { policyRefreshPending: boolean }) {
  return result({ policy_refresh_pending: data.policyRefreshPending });
}

/** 规范化分页参数，页码从 1 开始。 */
export function pagination(p: API.PaginationParam) {
  return { current: Number(p.current ?? 1), pageSize: Number(p.pageSize ?? 10) };
}
