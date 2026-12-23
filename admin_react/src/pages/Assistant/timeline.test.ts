/** @jest-environment node */
import { timeLabel, timestamp, canRegenerate } from './timeline';
import type { Run } from '@ddstarter/proto/agent/v1/agent_pb';

const now = new Date(2026, 11, 21, 12);
function turn(h: number, m: number) {
  return {
    createdAt: BigInt(+new Date(2026, 11, 21, h, m)),
    state: 'completed',
    prompt: '问题',
    text: '答案',
    files: [],
    tools: [],
  } as unknown as Run;
}

test('按本地日期、回复完成时刻与五分钟边界分组', () => {
  const first = turn(9, 0);
  expect(timeLabel(first, undefined, now)).toBe('今天 09:00');
  expect(timeLabel(turn(9, 4), first, now)).toBe('');
  expect(timeLabel(turn(9, 5), first, now)).toBe('今天 09:05');
  expect(
    timeLabel(turn(9, 6), { ...first, repliedAt: turn(9, 4).createdAt }, now),
  ).toBe('');
  expect(timeLabel(turn(0, 0), turn(0, -1), now)).toBe('今天 00:00');
  expect(timeLabel(turn(0, -1), undefined, now)).toBe('昨天 23:59');
  expect(timestamp(first.createdAt)).toBe('09:00');
  expect(timestamp(0n)).toBeUndefined();
});
test('只有普通回复可重新生成', () => {
  const r = turn(10, 0);
  expect(canRegenerate(r)).toBe(true);
  for (const change of [
    { directAction: true },
    { state: 'running' },
    { files: [{}] },
    { tools: [{}] },
    { approval: {} },
  ]) {
    expect(canRegenerate({ ...r, ...change } as Run)).toBe(false);
  }
});
