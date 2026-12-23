import { msg } from '@/i18n';
import type { RoleSummary } from '@ddstarter/proto/system/v1/system_pb';
import { id, numberOf, pagination, result, roles } from './rpc';

/** 转换角色公共字段，版本及菜单仅由详情接口提供。 */
function summary(r: Omit<RoleSummary, '$typeName'>): API.Role {
  return { id: numberOf(r.id), name: r.name, code: r.code, description: r.description,
    sequence: numberOf(r.sequence), status: r.status, created_at: r.createdAt, updated_at: r.updatedAt };
}
function input(r: API.Role) {
  return { name: r.name, code: r.code, description: r.description, sequence: id(r.sequence),
    status: r.status, menus: r.menus?.map(m => ({ menuId: id(m.menu_id) })) };
}

/** 按条件查询角色。 */
export async function fetchRole(p: API.PaginationParam) {
  const res = await roles.listRoles({ ...pagination(p), name: p.name, code: p.code });
  return result(res.items.map(summary), res.total);
}

/** 按编号读取角色。 */
export async function getRole(key: number) {
  const { item } = await roles.getRole({ id: id(key) });
  if (!item) throw new Error(msg('errors.role'));
  return result<API.Role>({ ...summary(item), version: item.version,
    account_count: item.accountCount === undefined ? undefined : numberOf(item.accountCount),
    menus: item.menus.map(m => ({ menu_id: String(m.menuId), role_id: numberOf(m.roleId) })) });
}

/** 新建角色。 */
export async function addRole(r: API.Role) {
  return result(await roles.createRole(input(r)));
}

/** 按编号更新角色，同时提交最近读取的版本和完整菜单集合。 */
export async function updateRole(key: number, r: API.Role) {
  return result(await roles.updateRole({ ...input(r), id: id(key), version: r.version }));
}

/** 按编号删除角色。 */
export async function delRole(key: number) {
  return result(await roles.deleteRole({ id: id(key) }));
}
