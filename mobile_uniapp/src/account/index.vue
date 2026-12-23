<script setup lang="ts">
import { ref } from 'vue';
import { onShow, onHide } from '@dcloudio/uni-app';
import {
  call,
  loggedIn,
  changeSession,
  wxCode,
  encodeText,
  decodeText,
  key,
} from '../platform/api';
import type { MemberProfile, MemberFileInfo } from '@ddstarter/proto/mobile';
import project from '../project.json';
const profile = ref<MemberProfile>(),
  files = ref<MemberFileInfo[]>([]),
  name = ref(''),
  account = ref(''),
  password = ref(''),
  busy = ref(false),
  error = ref(''),
  text = ref(''),
  file = ref('清单.txt'),
  next = ref('');
let uploadID = '',
  visible = true;
function clear() {
  profile.value = undefined;
  files.value = [];
  password.value = '';
  text.value = '';
  name.value = '';
  uploadID = '';
  next.value = '';
}
async function act(fn: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    await fn();
  } catch (e) {
    if (!loggedIn()) clear();
    error.value = e instanceof Error ? e.message : '网络异常，请重试';
  } finally {
    busy.value = false;
  }
}
async function list(more = false) {
  const page = await call('member.v1.MemberService/ListFiles', { before: more ? next.value : '0' });
  files.value = [...(more ? files.value : []), ...(page.files || [])];
  next.value = page.next || '';
}
async function load() {
  const p = (await call('member.v1.MemberService/GetProfile', {})).profile;
  if (!visible) return;
  profile.value = p;
  name.value = p?.name || '';
  await list();
}
function login(mode: string) {
  act(async () => {
    const body = { account: account.value, password: password.value };
    const auth =
      mode === 'wx'
        ? await call('member.v1.MemberService/WechatLogin', { code: await wxCode() })
        : mode === 'register'
        ? await call('member.v1.MemberService/Register', body)
        : await call('member.v1.MemberService/Login', body);
    clear();
    changeSession(auth.token);
    await load();
  });
}
function bind() {
  act(async () => {
    profile.value = (
      await call('member.v1.MemberService/BindWechat', { code: await wxCode() })
    ).profile;
  });
}
function save() {
  act(async () => {
    profile.value = (
      await call('member.v1.MemberService/UpdateProfile', { name: name.value })
    ).profile;
  });
}
function logout(allDevices: boolean) {
  act(async () => {
    await call('member.v1.MemberService/Logout', { allDevices });
    clear();
    changeSession();
  });
}
function upload() {
  act(async () => {
    uploadID ||= key();
    await call('member.v1.MemberService/UploadFile', {
      name: file.value,
      content: encodeText(text.value),
      requestId: uploadID,
    });
    uploadID = '';
    text.value = '';
    await list();
  });
}
function download(f: MemberFileInfo) {
  act(async () => {
    const res = await call('member.v1.MemberService/DownloadFile', { id: f.id });
    text.value = decodeText(res.content || '');
    file.value = f.name || '';
    uploadID = '';
  });
}
function chat() {
  uni.navigateTo({ url: '/assistant/index' });
}
onShow(() => {
  visible = true;
  if (loggedIn()) act(load);
  else clear();
});
onHide(() => {
  visible = false;
  password.value = '';
});
function changed() {
  uploadID = '';
}
</script>
<template>
  <view class="screen">
    <text class="title">我的空间</text><text v-if="error" class="error">{{ error }}</text
    ><text v-if="busy" class="hint">正在处理…</text>
    <view v-if="!profile" class="sheet">
      <input v-model="account" placeholder="账号，4 至 32 位英文、数字或下划线" maxlength="32" />
      <input v-model="password" password placeholder="密码，8 至 72 字节" maxlength="72" />
      <button :disabled="busy || !account || !password" @tap="login('login')">登录</button>
      <button class="alt" :disabled="busy || !account || !password" @tap="login('register')">
        注册新会员
      </button>
      <!-- #ifdef MP-WEIXIN -->
      <button class="alt" :disabled="busy" @tap="login('wx')">已绑定微信登录</button>
      <!-- #endif -->
    </view>
    <template v-else>
      <view class="sheet"
        ><text>个人资料</text><input v-model="name" maxlength="48" placeholder="显示名称" /><button
          class="alt"
          :disabled="busy || !name.trim()"
          @tap="save"
        >
          保存名称
        </button>
        <!-- #ifdef MP-WEIXIN -->
        <button v-if="!profile.wechatBound" :disabled="busy" @tap="bind">
          绑定当前微信到此会员
        </button>
        <!-- #endif -->
        <button v-if="project.agent && profile.assistant" @tap="chat">文本助手</button></view
      >
      <view class="sheet"
        ><text>我的文件</text>
        <input v-model="file" :disabled="busy" placeholder="文件名.txt" @input="changed" />
        <textarea
          v-model="text"
          :disabled="busy"
          maxlength="-1"
          placeholder="粘贴内容或下载已有文件到此处"
          @input="changed"
        />
        <button :disabled="busy || !text || !file" @tap="upload">上传为新文件</button>
        <button v-for="f in files" :key="f.id" class="alt" :disabled="busy" @tap="download(f)">
          下载 {{ f.name }} · {{ f.size }} 字节
        </button>
        <button v-if="next" class="alt" :disabled="busy" @tap="act(() => list(true))">
          更多文件
        </button>
      </view>
      <view class="sheet"
        ><text>登录设置</text
        ><button class="alt" :disabled="busy" @tap="logout(false)">退出本机</button
        ><button class="alt" :disabled="busy" @tap="logout(true)">退出全部设备</button></view
      > </template
    ><text class="hint"
      >使用须知与隐私 ·
      账号用于验证身份。文件仅在手动上传后同步到本人的会员空间，微信身份需要主动绑定。</text
    ></view
  >
</template>
