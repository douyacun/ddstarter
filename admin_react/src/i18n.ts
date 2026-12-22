import { getIntl } from '@umijs/max';
import type zh from './locales/zh-CN';

export type MessageKey = keyof typeof zh;

/** 按调用时的 Umi 语言格式化消息，异步回调不缓存旧语言。 */
export function msg(id: MessageKey, values?: Record<string, string | number>) {
  return getIntl().formatMessage({ id }, values);
}
