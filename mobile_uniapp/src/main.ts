import { createSSRApp } from 'vue';
import App from './App.vue';
// 每次启动创建独立的应用状态，不从本地存储恢复明文令牌。
export function createApp() {
  return { app: createSSRApp(App) };
}
