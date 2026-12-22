/** @jest-environment node */
import zh from '@/locales/zh-CN';
import en from '@/locales/en-US';
import { menuLabels, filterMenus, parentKeys } from './filter';

const tree = [
  {
    id: 1,
    name: '系统',
    code: 'system',
    children: [
      { id: 2, name: '用户', code: 'user' },
      { id: 3, name: '角色', code: 'role' },
    ],
  },
];

test('名称和编码匹配同一菜单，保留并展开祖先', () => {
  const hits = filterMenus(tree, { name: ' 用户 ', code: 'USER' });
  expect(hits[0].children?.map((row) => row.id)).toEqual([2]);
  expect(parentKeys(hits)).toEqual([1]);
  expect(filterMenus(tree, { name: '系统', code: 'user' })).toEqual([]);
});

test('清空搜索恢复未裁剪的菜单树', () => {
  filterMenus(tree, { name: '角色' });
  expect(filterMenus(tree, {})).toBe(tree);
  expect(tree[0].children).toHaveLength(2);
});

test('完整编码翻译菜单和操作，搜索使用显示名，未知名称与编辑原值保留', () => {
  const source = [{ code: 'system', children: [
    { code: 'user', name: '原名称', children: [{ code: 'add', type: 'button', name: 'Add' }] },
    { code: 'custom', name: '自定义' },
  ] }];
  const english = menuLabels(source, en);
  expect(english[0].children?.[0].name).toBe('User');
  expect(english[0].children?.[1].name).toBe('自定义');
  expect(filterMenus(english, { name: 'User' })).toHaveLength(1);
  expect(menuLabels(source, zh)[0].children?.[0].children?.[0].name).toBe('添加');
  expect(source[0].children[0].name).toBe('原名称');
});
