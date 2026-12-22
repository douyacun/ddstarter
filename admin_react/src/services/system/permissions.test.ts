/** @jest-environment node */

import access from '../../access';
import { loginURL } from '../../utils/auth';
import { canOperate } from './permissions';

test('列表权限不授予写入，未加载时拒绝', () => {
  for (const action of ['add', 'copy', 'edit', 'delete']) {
    expect(canOperate(['system.role.list'], 'system.role', action)).toBe(false);
    expect(canOperate(undefined, 'system.role', action)).toBe(false);
  }
});
test('复制与修改分别校验操作和详情权限', () => {
  const grants = ['system.role.create', 'system.role.read'];
  expect(canOperate(grants, 'system.role', 'copy')).toBe(true);
  expect(canOperate(grants, 'system.role', 'edit')).toBe(false);
  expect(canOperate(grants, 'system.user', 'add')).toBe(false);
  expect(canOperate(['system.role.update'], 'system.role', 'edit')).toBe(false);
});

test('共享的列表权限不能替代页面菜单', () => {
  const currentUser = { permissions: ['system.role.list', 'system.user.list'] };
  expect(access({ currentUser, flatMenus: { 'system.user': {} } })).toMatchObject({
    showAssistant: false, showMenus: false, showUsers: true, showRoles: false, showSystem: true,
  });
  expect(access().showSystem).toBe(false);
});

test('助手入口只认专属授权，换号或撤权时关闭', () => {
  const currentUser = {permissions: ['agent.assistant.use']};
  expect(access({currentUser}).showAssistant).toBe(true);
  expect(access({currentUser: {permissions: ['system.role.update']}}).showAssistant).toBe(false);
  expect(access().showAssistant).toBe(false);
});

test('新增管理页面要求有效菜单和独立列表权限，写权限不能代替读取',()=>{
 for(const section of ['audits','logins','sessions','settings']){
  const key='system.'+section;
  const flatMenus={[key]:{}};
  expect(access({flatMenus,currentUser:{permissions:[key+'.write']}}).showSystem).toBe(false);
  expect(access({flatMenus,currentUser:{permissions:[key+'.list']}}).showSystem).toBe(true);
  expect(access({currentUser:{permissions:[key+'.list']}}).showSystem).toBe(false);
 }
});

test('助手入口仅接受使用或配置引导权限', () => {
  const visible = (permissions: string[]) =>
    access({ currentUser: { permissions } }).showAssistant;
  expect(visible([])).toBe(false);
  expect(visible(['system.role.read'])).toBe(false);
  expect(visible(['agent.assistant.setup'])).toBe(true);
  expect(visible(['agent.assistant.use'])).toBe(true);
});

test.each(['members', 'dictionary'])('已删除的 %s 菜单不能单独显示系统设置', (name) => {
  expect(access({
    currentUser: { permissions: ['system.' + name + '.list'] },
    flatMenus: { ['system.' + name]: {} },
  }).showSystem).toBe(false);
});

test.each(['user', 'sessions', 'audits', 'logins'])('合并入口只开放已授权的 %s 标签', (name) => {
  const key = 'system.' + name;
  const state = access({currentUser: {permissions: [key + '.list']}, flatMenus: {[key]: {}}});
  expect(state).toMatchObject({
    showUserPage: name === 'user' || name === 'sessions',
    showAuditPage: name === 'audits' || name === 'logins',
    showUsers: name === 'user',
    showSessions: name === 'sessions',
    showAudits: name === 'audits',
    showLogins: name === 'logins',
  });
});

test.each([
  [[], false],
  [['agent.assistant.setup'], false],
  [['agent.assistant.use'], true],
] as const)('首页按对话权限判断 %j', (permissions, expected) => {
  expect(access({currentUser: {permissions: [...permissions]}}).canUseAssistant).toBe(expected);
});

test('登录保留站内目标及标签，首页和登录页不生成循环跳转', () => {
  const target = loginURL({ pathname: '/system/user', search: '?tab=sessions', hash: '#list' });
  expect(new URL(target, 'https://example.org').searchParams.get('redirect')).toBe('/system/user?tab=sessions#list');
  for (const pathname of ['/', '/user/login/']) {
    expect(loginURL({ pathname, search: '', hash: '' })).toBe('/user/login');
  }
});
