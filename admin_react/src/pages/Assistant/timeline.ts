import { msg } from '@/i18n';
import type { Run } from '@ddstarter/proto/agent/v1/agent_pb';

const two = (value: number) => String(value).padStart(2, '0');
const clock = (date: Date) =>
  two(date.getHours()) + ':' + two(date.getMinutes());
const day = (date: Date) =>
  date.getFullYear() +
  '-' +
  two(date.getMonth() + 1) +
  '-' +
  two(date.getDate());

// 旧记录没有回复时间，不用提问时刻冒充。
export function timestamp(ms: bigint) {
  if (!ms) return undefined;
  return clock(new Date(Number(ms)));
}

// 首条、跨本地日期或相隔至少五分钟时分组。长时间生成的回复以实际完成时刻为准。
export function timeLabel(run: Run, previous?: Run, now = new Date()) {
  if (!run.createdAt) return '';
  const date = new Date(Number(run.createdAt));
  const prior = previous?.createdAt;
  const end = previous?.repliedAt || prior;
  if (
    prior &&
    end &&
    day(date) === day(new Date(Number(prior))) &&
    run.createdAt - end < 300000n
  )
    return '';
  const yesterday = new Date(now);
  yesterday.setDate(now.getDate() - 1);
  const label =
    day(date) === day(now)
      ? msg('chat.today')
      : day(date) === day(yesterday)
        ? msg('chat.yesterday')
        : day(date);
  return label + ' ' + clock(date);
}

// 仅普通回复可重新生成，避免重新触发工具、附件处理或审批。
export function canRegenerate(run: Run) {
  return (
    run.state === 'completed' &&
    !!run.prompt &&
    !!run.text &&
    !run.directAction &&
    !run.files.length &&
    !run.tools.length &&
    !run.approval
  );
}
