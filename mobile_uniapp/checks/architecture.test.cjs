const test = require('node:test');
const assert = require('node:assert/strict');
const { scan, routes } = require('./architecture.cjs');
const full = { member: true, agent: true };
const home = 'src/pages/home/index.vue';
const member = 'src/account/index.vue';
const assistant = 'src/assistant/index.vue';
const vue = body => '<script setup lang="ts">' + body + '</script>';
for (const [name, file, source, rule] of [
  ['主入口装配', 'src/main.ts', "import App from './App.vue'"],
  ['合法类型', member, vue("import type { Calls } from '@ddstarter/proto/mobile'")],
  ['分包内组件', assistant, vue("import { cursor } from './memberSurface'")],
  ['路由跳转', home, vue("uni.navigateTo({url:'/account/index'})")],
  ['未登记目录', 'src/helpers/a.ts', 'export {}', 'M01'],
  ['主包静态引入分包', home, vue("import '@/assistant/index.vue'"), 'M02'],
  ['分包间动态引用', member, vue("import('../assistant/index.vue')"), 'M02'],
  ['平台反向导出', 'src/platform/x.ts', "export * from '../pages/home/index.vue'", 'M02'],
  ['跨端引用', 'src/platform/x.ts', "require('../../../admin_react/src/access')", 'M02'],
  ['协议值', member, vue("import { Calls } from '@ddstarter/proto/mobile'"), 'M03'],
  ['后台协议', member, vue("import type {Role} from '@ddstarter/proto/system/v1/system_pb'"), 'M03'],
  ['全量运行时', member, vue("import('@bufbuild/protobuf')"), 'M03'],
  ['页面直连', member, vue('uni.request({})'), 'M04'],
  ['原生微信登录', member, vue("wx['login']()"), 'M04'],
  ['内联网络请求', member, '<template><button @tap="uni.request({})" /></template>', 'M04'],
  ['存储别名', member, vue('const storage=(uni); storage.setStorageSync(k,v)'), 'M05'],
  ['解构存储', member, vue('const {setStorage:save}=wx'), 'M05'],
  ['请求别名', member, vue('const platform=wx; platform.request({})'), 'M04'],
  ['本地存储', member, vue("uni.setStorageSync('key',token)"), 'M05'],
  ['微信文件写入', member, vue('wx.getFileSystemManager().writeFileSync(path, token)'), 'M05'],
  ['异步文件写入', member, vue('uni.getFileSystemManager().writeFile({data: token})'), 'M05'],
  ['文件管理器变量', member, vue("const fs = wx.getFileSystemManager(); fs['appendFileSync'](path, token)"), 'M05'],
  ['读取本地文件', member, vue('wx.getFileSystemManager().readFileSync(path)')],
  ['插值写入', member, '<template><view>{{ uni.setStorageSync(key, token) }}</view></template>', 'M05'],
  ['执行外部数据', assistant, vue('eval(answer)'), 'M06'],
  ['渲染外部文本', assistant, '<template><view v-html="answer" /></template>', 'M06'],
  ['助手富文本', assistant, '<template><rich-text :nodes="answer" /></template>', 'M06'],
]) {
  test(name, () => {
    const errors = scan(file, source, full);
    if (!rule) assert.deepEqual(errors, []);
    else assert.ok(errors.some(e => e.includes('[' + rule + ']')), errors.join('\n'));
  });
}
test('入口开关、主包、分包和真实文件必须一致', () => {
  const pages = [{ path: 'pages/home/index' }];
  const account = { root: 'account', pages: [{ path: 'index' }] };
  const config = { pages, subPackages: [account] };
  const solo = { member: true, agent: false };
  assert.deepEqual(routes(solo, config, () => true), []);
  assert.ok(routes(solo, config, () => false).length);
  assert.ok(routes(full, config, () => true).length);
  assert.ok(routes(solo, { pages, subPackages: [account, account] }, () => true).length);
  assert.ok(scan(assistant, vue('const x = 1'), solo).length);
});
