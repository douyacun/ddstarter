<script setup lang="ts">
import { ref, computed } from 'vue';
import { onShow, onHide, onUnload } from '@dcloudio/uni-app';
import { capability, counts, cursor, readSurface } from './memberSurface';
import { call, key, epoch, decodeText } from '../platform/api';
import type { AgentRun } from '@ddstarter/proto/mobile';
const text = ref(''),
  run = ref<AgentRun>(),
  busy = ref(false),
  error = ref(''),
  active = ref(false);
const desk = ref(false),
  draft = ref(''),
  ready = ref(false),
  stats = computed(() => counts(draft.value));
let draftId = '';
// 后台切换、注销或失权时丢弃所有私有结果。普通隐藏只停止订阅。
function clear() {
  accept();
  sid = '';
  draftId = '';
  request = '';
  sessionKey = key();
  draft.value = '';
  text.value = '';
  desk.value = false;
  ready.value = false;
}
function valid(g: number) {
  if (g !== generation) return false;
  if (epoch() === user) return true;
  clear();
  error.value = '请返回会员空间重新登录';
  return false;
}
// 终态卡片按固定尾部游标恢复，网络中断可重试读取，绝不重发消息。
async function restore(g: number) {
  const current = run.value;
  if (!current || !valid(g)) return;
  const after = cursor(current);
  if (after === undefined) {
    ready.value = false;
    desk.value = false;
    return;
  }
  const page = await call('agent.v1.AgentService/ListEvents', {
    runId: current.runId,
    afterSequence: String(after),
  });
  if (!valid(g) || run.value?.runId !== current.runId) return;
  const data = readSurface(current, page.events || [], (raw) =>
    typeof raw === 'string' ? decodeText(raw) : ''
  );
  ready.value = !!data;
  if (!data) {
    desk.value = false;
    draft.value = '';
    draftId = '';
    return;
  }
  if (draftId !== current.runId) {
    draft.value = current.text!;
    draftId = current.runId!;
  }
}
function bringBack() {
  if (text.value || !draft.value.trim() || draft.value.length > 3000) return;
  text.value = draft.value;
  changed();
  desk.value = false;
}
let sid = '',
  request = '',
  sessionKey = key(),
  generation = 0,
  timer: ReturnType<typeof setTimeout>,
  user = epoch();
// 页面隐藏只结束补发请求，后台任务继续。每次显示先重验身份并读取最新快照。
function hide() {
  generation++;
  clearTimeout(timer);
}
function accept(r?: AgentRun) {
  if (r?.runId !== run.value?.runId) {
    ready.value = false;
    desk.value = false;
    draft.value = '';
    draftId = '';
  }
  run.value = r;
  active.value = !!r && ['queued', 'running'].includes(r.state || '');
}
async function poll(g: number) {
  if (!valid(g)) return;
  try {
    if (!active.value) {
      await restore(g);
      return;
    }
    const r = run.value!;
    const page = await call('agent.v1.AgentService/ListEvents', {
      runId: r.runId,
      afterSequence: r.sequence,
    });
    if (!valid(g)) return;
    for (const e of page.events || []) {
      const current = run.value!;
      const seq = Number(e.sequence),
        before = Number(current.sequence);
      if (e.runId !== r.runId || !Number.isSafeInteger(seq) || !Number.isSafeInteger(before))
        throw Error('消息无效');
      if (seq <= before) continue;
      if (
        seq !== before + 1 ||
        (e.snapshot && (e.snapshot.runId !== r.runId || Number(e.snapshot.sequence) !== seq))
      )
        throw Error('消息不连续，请刷新');
      accept(
        e.snapshot || {
          ...current,
          sequence: e.sequence,
          text: (current.text || '') + (e.delta || ''),
        }
      );
    }
    if (!active.value) await restore(g);
    else timer = setTimeout(() => poll(g), 650);
  } catch {
    if (valid(g)) error.value = '接收中断，请刷新恢复';
  }
}
async function action(fn: (g: number) => Promise<void>) {
  hide();
  const g = generation;
  busy.value = true;
  error.value = '';
  try {
    if (epoch() !== user) {
      clear();
      throw Error('请返回会员空间重新登录');
    }
    await fn(g);
    if (g === generation) void poll(g);
  } catch (e) {
    if (g === generation) {
      if (epoch() !== user) {
        clear();
      }
      error.value = e instanceof Error ? e.message : '网络异常，请刷新';
    }
  } finally {
    if (g === generation) busy.value = false;
  }
}
function refresh() {
  action(async (g) => {
    const p = await call('member.v1.MemberService/GetProfile', {});
    if (!valid(g)) return;
    if (!p.profile?.assistant) {
      clear();
      throw Error('当前没有助手权限');
    }
    const rows = await call('agent.v1.AgentService/ListSessions', {});
    if (!valid(g)) return;
    sid = sid || rows.items?.[0]?.sessionId || '';
    if (sid) {
      const s = await call('agent.v1.AgentService/GetSession', { sessionId: sid });
      if (g === generation) {
        accept(s.runs?.[0]);
        if (request && run.value?.requestId === request) {
          request = '';
          text.value = '';
        }
      }
    }
  });
}
function send() {
  action(async (g) => {
    if (!sid) {
      const c = await call('agent.v1.AgentService/CreateSession', {
        agent: 'member',
        requestId: sessionKey,
      });
      if (!valid(g)) return;
      sid = c.item!.sessionId!;
    }
    request ||= key();
    const r = await call('agent.v1.AgentService/CreateRun', {
      sessionId: sid,
      requestId: request,
      prompt: text.value,
      ui: capability,
    });
    if (!valid(g)) return;
    accept(r.run);
    text.value = '';
    request = '';
  });
}
function stop() {
  action(async (g) => {
    const r = await call('agent.v1.AgentService/CancelRun', { runId: run.value?.runId });
    if (g === generation) accept(r.run);
  });
}
onShow(refresh);
onHide(hide);
onUnload(hide);
function changed() {
  request = '';
}
</script>
<template>
  <view v-if="desk && ready" class="screen">
    <text class="title">文本工作台</text>
    <text class="hint">{{ stats.characters }} 字符 · {{ stats.lines }} 行 · 仅在本页保留</text>
    <textarea
      class="editor"
      v-model="draft"
      :maxlength="-1"
      :disabled="busy"
      placeholder="编辑整理结果"
    />
    <text class="hint">{{
      text
        ? '请先清空对话输入框。'
        : draft.length > 3000
        ? '带回对话前请缩短至 3000 字符以内。'
        : '带回对话后由你决定是否发送。'
    }}</text>
    <text v-if="error" class="error">{{ error }}</text>
    <button :disabled="busy || !!text || !draft.trim() || draft.length > 3000" @tap="bringBack">
      带回对话
    </button>
    <button class="alt" @tap="desk = false">返回对话</button>
  </view>
  <view v-else class="screen"
    ><text class="title">文本助手</text
    ><text class="hint">提交的消息将发送给 DeepSeek，不会读取其他文件。</text>
    <view v-if="run" class="sheet"
      ><text class="hint">{{ run.prompt }}</text
      ><text selectable class="result">{{
        run.text || run.reason || (active ? '生成中…' : '已停止')
      }}</text>
      <view v-if="ready">
        <text class="hint"
          >{{ stats.characters }} 字符 · {{ stats.lines }} 行{{
            draft !== run.text ? ' · 已编辑' : ''
          }}</text
        >
        <button class="alt" :disabled="busy" @tap="desk = true">在工作台打开</button>
      </view></view
    >
    <text v-if="error" class="error">{{ error }}</text
    ><button v-if="error" class="alt" @tap="refresh">刷新对话</button>
    <textarea
      v-model="text"
      :disabled="busy || active"
      placeholder="输入需要整理的内容"
      maxlength="3000"
      @input="changed"
    />
    <button v-if="active" :disabled="busy" @tap="stop">停止</button
    ><button v-else :disabled="busy || !text.trim()" @tap="send">发送</button></view
  >
</template>

<style scoped>
.editor {
  height: 48vh;
  line-height: 1.7;
  background: white;
  border: 1px solid #dbe5df;
}
</style>
