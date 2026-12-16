/** @jest-environment node */
import { mergeEvent, running } from './events';
import type { Run, RunEvent } from '../../gen/agent/v1/agent_pb';

test('重复事件、切换会话、跳号与重连快照', () => {
  const run = { runId: 'a', sequence: 1n, state: 'running', text: '甲' } as Run;
  const event = {
    runId: 'a',
    sequence: 2n,
    payload: { case: 'delta', value: '乙' },
  } as RunEvent;
  const next = mergeEvent(run, event);
  expect(next.text).toBe('甲乙');
  expect(mergeEvent(next, event)).toBe(next);
  expect(mergeEvent(run, { ...event, runId: 'b' })).toBe(run);
  expect(() => mergeEvent(run, { ...event, sequence: 3n })).toThrow();
  const done = { ...next, sequence: 4n, state: 'waiting' };
  expect(
    mergeEvent(run, {
      ...event,
      sequence: 4n,
      payload: { case: 'snapshot', value: done },
    })
  ).toBe(done);
  expect(running(done)).toBe(false);
  expect(running({ ...done, state: 'deciding' })).toBe(true);
});
