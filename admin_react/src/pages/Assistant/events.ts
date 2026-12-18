import { collect, type View } from './surface';
import type { Run, RunEvent } from '@/gen/agent/v1/agent_pb';

// 快照可以直接恢复，增量必须连续。重复、迟到或来自其他任务的事件不能覆盖现有回复。
export function mergeEvent(run: View, event: RunEvent): View {
  if (event.runId !== run.runId || event.sequence <= run.sequence) return run;
  const { payload, sequence } = event;
  if (run.ui && sequence !== run.sequence + 1n)
    throw new Error('界面事件不连续');
  if (
    payload.case === 'snapshot' &&
    payload.value.runId === run.runId &&
    payload.value.sequence === sequence
  )
    return !run.ui
      ? payload.value
      : {
          ...payload.value,
          cards: run.cards,
          frames: run.frames,
          incompatible: run.incompatible,
        };
  if (sequence !== run.sequence + 1n) throw new Error('回复不连续');
  const next = { ...run, sequence };
  switch (payload.case) {
    case 'ui':
      return collect(next, event);
    case 'delta':
      return { ...next, text: run.text + payload.value };
    case 'tool':
      return {
        ...next,
        tools: [
          ...run.tools.filter((v) => v.id !== payload.value.id),
          payload.value,
        ],
      };
    case 'usage':
      return {
        ...next,
        usage: [
          ...run.usage.filter((v) => v.id !== payload.value.id),
          payload.value,
        ],
      };
    case 'artifact':
      return {
        ...next,
        files: [
          ...run.files.filter((v) => v.id !== payload.value.id),
          payload.value,
        ],
      };
    default:
      throw new Error('无法读取回复');
  }
}

// 等待确认时结束订阅，由用户决议后重新打开。
export function running(run?: Run) {
  return !!run && ['queued', 'running', 'deciding'].includes(run.state);
}
