<script setup lang="ts">
import { ref } from 'vue';
import { onShow, onHide, onUnload } from '@dcloudio/uni-app';
import { call, key, epoch } from '../platform/api';
import type { AgentRun } from '../gen/rpc';
const text = ref(''),
  run = ref<AgentRun>(),
  busy = ref(false),
  error = ref(''),
  active = ref(false);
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
  run.value = r;
  active.value = !!r && ['queued', 'running'].includes(r.state || '');
}
async function poll(g: number) {
  if (!active.value || g !== generation) return;
  try {
    const r = run.value!;
    const page = await call('agent.v1.AgentService/ListEvents', {
      runId: r.runId,
      afterSequence: r.sequence,
    });
    if (g !== generation) return;
    for (const e of page.events || []) {
      const current = run.value!;
      if (e.runId !== r.runId || Number(e.sequence) <= Number(current.sequence)) continue;
      if (Number(e.sequence) !== Number(current.sequence) + 1) throw Error('消息不连续，请刷新');
      accept(
        e.snapshot || {
          ...current,
          sequence: e.sequence,
          text: (current.text || '') + (e.delta || ''),
        }
      );
    }
    if (active.value) timer = setTimeout(() => poll(g), 650);
  } catch {
    if (g === generation) error.value = '接收中断，请刷新恢复';
  }
}
async function action(fn: (g: number) => Promise<void>) {
  hide();
  const g = generation;
  busy.value = true;
  error.value = '';
  try {
    if (epoch() !== user) {
      accept();
      text.value = '';
      throw Error('请返回会员空间重新登录');
    }
    await fn(g);
    if (g === generation) void poll(g);
  } catch (e) {
    if (g === generation) {
      if (epoch() !== user) {
        accept();
        text.value = '';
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
    if (g !== generation) return;
    if (!p.profile?.assistant) {
      accept();
      throw Error('当前没有助手权限');
    }
    const rows = await call('agent.v1.AgentService/ListSessions', {});
    if (g !== generation) return;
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
      if (g !== generation) return;
      sid = c.item!.sessionId!;
    }
    request ||= key();
    const r = await call('agent.v1.AgentService/CreateRun', {
      sessionId: sid,
      requestId: request,
      prompt: text.value,
    });
    if (g !== generation) return;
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
  <view class="screen"
    ><text class="title">文本助手</text
    ><text class="hint">提交的消息将发送给 DeepSeek，不会读取其他文件。</text>
    <view v-if="run" class="sheet"
      ><text class="hint">{{ run.prompt }}</text
      ><text selectable class="result">{{
        run.text || run.reason || (active ? '生成中…' : '已停止')
      }}</text></view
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
