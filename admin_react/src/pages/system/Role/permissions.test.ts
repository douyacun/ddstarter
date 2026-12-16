/** @jest-environment node */

import {
  bulkPages,
  changes,
  flatten,
  grantTree,
  isBuiltinAdmin,
  permissionRows,
  roleIds,
  toggleGrant,
} from './permissions';

const page = (id: number, extra: API.Menu = {}): API.Menu => ({
  id,
  status: 1,
  type: 'page',
  has_write: false,
  ...extra,
});
const all = flatten(
  grantTree([
    page(2, {
      children: [
        page(3, { children: [page(4, { type: 'button', has_write: true })] }),
        page(8, { has_write: true }),
        page(9, { has_write: undefined }),
        page(10, { status: 0 }),
      ],
    }),
  ]),
);
const [group, menu, action] = all;

test('只读批选排除操作、写入、停用和资源未知项', () => {
  expect(toggleGrant(all, new Set(), group, true)).toEqual(new Set(['2', '3']));
  expect(
    bulkPages(
      flatten(grantTree([page(5, { has_write: true, children: [page(6)] })])),
    ),
  ).toEqual([]);
});
test('勾选操作补齐依赖，取消页面清理子项及空目录，保留历史绑定', () => {
  const old = roleIds({ menus: [{ menu_id: '10' }] });
  const next = toggleGrant(all, old, action, true);
  expect(changes(all, old, next).added.map((n) => n.id)).toEqual([
    '2',
    '3',
    '4',
  ]);
  expect(toggleGrant(all, next, menu, false)).toEqual(old);
  expect(old).toEqual(new Set(['10']));
});
test('取消操作保留访问权，其他页面仍依赖目录', () => {
  const next = toggleGrant(all, new Set(['2', '3', '4', '8']), action, false);
  expect(next).toEqual(new Set(['2', '3', '8']));
  expect(toggleGrant(all, next, menu, false)).toEqual(new Set(['2', '8']));
});
test('今日概览可作为顶层页面，孤立按钮不可分配', () => {
  expect(
    grantTree([page(1, { parent_id: 9001 }), page(4, { type: 'button' })]).map(
      (n) => n.kind,
    ),
  ).toEqual(['page']);
});
test('内置管理员与普通角色区分', () => {
  expect(isBuiltinAdmin({ id: 1, code: 'admin' })).toBe(true);
  expect(isBuiltinAdmin({ id: 2, code: 'admin' })).toBe(false);
});

test('混合目录直属按钮可搜索、单独取消，保留子页面并且批选不会恢复按钮', () => {
  const root = grantTree([
    page(2, {
      children: [
        page(3),
        page(20, { type: 'button', name: '导出报表', has_write: true }),
        page(21, { children: [page(22), page(23, { type: 'button' })] }),
      ],
    }),
  ])[0];
  const nodes = flatten([root]);
  const rows = permissionRows(root, (n) => n.label.includes('导出报表'));
  expect(rows.map((r) => r.owner.id)).toEqual(['2']);
  expect(
    permissionRows(root, () => true).flatMap((r) => r.buttons.map((b) => b.id)),
  ).toEqual(['20', '23']);
  const copied = new Set(['2', '3', '20']);
  const next = toggleGrant(nodes, copied, rows[0].buttons[0], false);
  expect(next).toEqual(new Set(['2', '3']));
  expect(toggleGrant(nodes, next, root, true).has('20')).toBe(false);
  expect(
    permissionRows(root, (n) => next.has(n.id)).map((r) => r.owner.id),
  ).toEqual(['3']);
});
