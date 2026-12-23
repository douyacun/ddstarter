import { msg } from '@/i18n';
import type { Menu } from '@ddstarter/proto/system/v1/system_pb';
import { id, menus, numberOf, result } from './rpc';

/** 递归转换菜单及资源，保留未返回写入分类时的缺省值。 */
export function menuView(m: Menu): API.Menu {
  return { id: numberOf(m.id), parent_id: numberOf(m.parentId), parent_path: m.parentPath,
    name: m.name, code: m.code, description: m.description, type: m.type,
    path: m.path, status: m.status, sequence: numberOf(m.sequence), has_write: m.hasWrite,
    created_at: m.createdAt, updated_at: m.updatedAt,
    children: m.children.length ? m.children.map(menuView) : undefined,
    resources: m.resources.map(r => ({ id: numberOf(r.id), menu_id: numberOf(r.menuId), path: r.path })) };
}
function input(m: API.Menu) {
  return { code: m.code, name: m.name, type: m.type, path: m.path, status: m.status,
    parentId: id(m.parent_id), parentPath: m.parent_path, sequence: id(m.sequence), description: m.description,
    resources: m.resources?.map(r => ({ path: r.path })) };
}

/** 按条件查询菜单。 */
export async function fetchMenu(p: API.PaginationParam) {
  const res = await menus.listMenus({ status: p.status == null ? undefined : Number(p.status),
    forRole: Number(p.for_role) === 1, ids: p.ids?.map(id) });
  return result(res.items.map(menuView));
}

/** 按编号读取菜单。 */
export async function getMenu(key: number) {
  const { item } = await menus.getMenu({ id: id(key) });
  if (!item) throw new Error(msg('errors.menu'));
  return result(menuView(item));
}

/** 新建菜单。 */
export async function addMenu(m: API.Menu) {
  return result(await menus.createMenu(input(m)));
}

/** 按编号更新菜单。 */
export async function updateMenu(key: number, m: API.Menu) {
  return result(await menus.updateMenu({ ...input(m), id: id(key) }));
}

/** 按编号删除菜单。 */
export async function delMenu(key: number) {
  return result(await menus.deleteMenu({ id: id(key) }));
}
