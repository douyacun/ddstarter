/** @jest-environment node */

import access from '../../access';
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
 for(const section of ['members','audits','logins','sessions','settings','dictionary']){
  const key='system.'+section;
  const flatMenus={[key]:{}};
  expect(access({flatMenus,currentUser:{permissions:[key+'.write']}}).showSystem).toBe(false);
  expect(access({flatMenus,currentUser:{permissions:[key+'.list']}}).showSystem).toBe(true);
  expect(access({currentUser:{permissions:[key+'.list']}}).showSystem).toBe(false);
 }
});
