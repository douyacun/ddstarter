import { getLocale } from '@umijs/max';
import { msg } from '@/i18n';
import {
  Code,
  ConnectError,
  createClient,
  type Interceptor,
} from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { message } from "antd";
import { create } from "@bufbuild/protobuf";
import { BaseParamSchema, type BaseResp } from "@ddstarter/proto/common/v1/base_pb";
import {
  OperationsService,
  AccountService,
  MenuService,
  RoleService,
  UserService,
} from "@ddstarter/proto/system/v1/system_pb";
import { getToken, loginURL, removeToken } from "@/utils/auth";

// 使用同源代理。拒绝或冲突只反馈一次，尤其不能自动重试已发生的写入。
const session: Interceptor = (next) => async (req) => {
  req.header.set('Accept-Language', getLocale());
  const token = getToken();
  if (token) req.header.set("Authorization", "Bearer " + token);
  const requestId = Array.from(
    crypto.getRandomValues(new Uint8Array(16)),
    (n) => n.toString(16).padStart(2, "0")
  ).join("");
  const attach = <T extends object>(msg: T) =>
    Object.assign(msg, { baseParam: create(BaseParamSchema, { requestId }) });
  if (req.stream) {
    const source = req.message;
    req = {
      ...req,
      message: (async function* () {
        for await (const item of source) yield attach(item);
      })(),
    };
  } else {
    attach(req.message);
  }
  try {
    const response = await next(req);
    const check = (item: object) => {
      const base = (item as { baseResp?: BaseResp }).baseResp;
      if (!base) throw new ConnectError(msg('errors.missing'), Code.DataLoss);
      if (base.requestId && base.requestId !== requestId)
        throw new ConnectError(msg('errors.mismatch'), Code.DataLoss);
      if (base.code !== BigInt(200)) {
        const error = new ConnectError(
          base.message || msg('errors.failed'),
          Code.FailedPrecondition
        );
        if (base.errorName) error.metadata.set("X-Error-Code", base.errorName);
        throw error;
      }
    };
    if (response.stream) {
      const stream = response.message;
      return {
        ...response,
        message: (async function* () {
          for await (const item of stream) {
            check(item);
            yield item;
          }
        })(),
      };
    } else {
      check(response.message);
    }
    if (
      [
        "UpdateRole",
        "DeleteRole",
        "UpdateUser",
        "DeleteUser",
        "UpdateMenu",
        "DeleteMenu",
      ].includes(req.method.name)
    ) {
      window.dispatchEvent(new Event("ddstarter:permissions"));
    }
    return response;
  } catch (cause) {
    const error = ConnectError.from(cause);
    if (req.signal?.aborted) throw error;
    if (error.code === Code.Unauthenticated && token && token === getToken()) {
      removeToken();
      if (window.location.pathname !== "/user/login")
        window.location.replace(loginURL(window.location));
    }
    // 刷新本身失败时不再次触发刷新。
    if (
      error.code === Code.PermissionDenied &&
      token &&
      token === getToken() &&
      req.service.typeName !== AccountService.typeName
    ) {
      window.dispatchEvent(new Event("ddstarter:permissions"));
    }
    const name = error.metadata.get("X-Error-Code") || error.rawMessage;
    if (["ROLE_VERSION_CONFLICT", "ROLE_CODE_EXISTS"].includes(name)) {
      throw Object.assign(error, { response: { data: { errorName: name } } });
    }
    const trace = error.metadata.get("X-Trace-Id") || requestId;
    const text =
      error.code === Code.Unavailable
        ? msg('errors.unavailable')
        : error.rawMessage;
    message.error(
      [Code.Internal, Code.Unknown, Code.Unavailable].includes(error.code)
        ? msg('errors.trace', { text, trace })
        : text
    );
    throw error;
  }
};
export const transport = createConnectTransport({
  baseUrl: "/api",
  interceptors: [session],
});
export const operations = createClient(OperationsService, transport);
export const account = createClient(AccountService, transport);
export const menus = createClient(MenuService, transport);
export const users = createClient(UserService, transport);
export const roles = createClient(RoleService, transport);

// ProTable 表单仍使用 number。拒绝不安全的转换，防止将一条记录的操作提交给另一条。
export function numberOf(value: bigint): number {
  const n = Number(value);
  if (!Number.isSafeInteger(n)) throw new Error(msg('errors.range'));
  return n;
}

/** 转为协议的 int64，缺省按零处理，拒绝已经丢失精度的数字。 */
export function id(value: string | number | undefined): bigint {
  if (typeof value === "number" && !Number.isSafeInteger(value))
    throw new Error(msg('errors.invalid'));
  return BigInt(value ?? 0);
}

/** 将成功的 RPC 结果适配为列表或表单结构，缺失总数保持未定义。 */
export function result<T>(data: T, total?: bigint) {
  return {
    success: true,
    data,
    total: total === undefined ? undefined : numberOf(total),
  };
}

/** 规范化分页参数，页码从 1 开始。 */
export function pagination(p: API.PaginationParam) {
  return {
    page: { number: Number(p.current ?? 1), size: Number(p.pageSize ?? 10) },
  };
}
