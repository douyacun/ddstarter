<script setup lang="ts">
import { ref, computed } from 'vue';
import project from '../../project.json';
const text = ref(''),
  result = computed(() =>
    [
      ...new Set(
        text.value
          .split('\n')
          .map((v) => v.trim())
          .filter(Boolean)
      ),
    ].join('\n')
  );
function copy() {
  uni.setClipboardData({
    data: result.value,
    fail: () => uni.showToast({ title: '复制失败，请手动选择文本', icon: 'none' }),
  });
}
function open() {
  uni.navigateTo({ url: '/account/index' });
}
</script>
<template>
  <view class="screen">
    <text class="hint">{{ project.name }} · 本地整理</text>
    <text class="title">清理清单中的重复行</text>
    <text class="hint">保留原顺序，去除空行与首尾空白。</text>
    <view class="sheet">
      <textarea
        v-model="text"
        maxlength="20000"
        placeholder="请粘贴文本，每行一项"
        aria-label="原文"
      />
      <text class="hint">整理结果</text
      ><text selectable class="result">{{ result || '输入后自动预览' }}</text>
      <button :disabled="!result" @tap="copy">复制结果</button
      ><button class="alt" :disabled="!text" @tap="text = ''">清空原文</button></view
    >
    <button v-if="project.member" @tap="open">我的会员空间</button>
    <view class="sheet"
      ><text>关于与隐私</text
      ><text class="hint"
        >当前页面不会上传文本。内容仅在本次打开期间保留。请仅处理有权使用的内容。</text
      ></view
    >
  </view>
</template>
