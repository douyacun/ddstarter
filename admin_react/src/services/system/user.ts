import { msg } from '@/i18n';
import type { User } from '@ddstarter/proto/system/v1/system_pb';
import { id, numberOf, pagination, result, users } from './rpc';

/** 将账号和角色投影为表单数据，不回填密码。 */
export function userView(u: User): API.User {
  return { id: numberOf(u.id), name: u.name, username: u.username, email: u.email,
    phone: u.phone, remark: u.remark, created_at: u.createdAt, updated_at: u.updatedAt, status: u.status,
    roles: u.roles.map(r => ({ role_id: numberOf(r.roleId), user_id: String(r.userId), role_name: r.roleName })) };
}
function input(u: API.User) {
  return { name: u.name, username: u.username, email: u.email, phone: u.phone, remark: u.remark,
    status: u.status, password: u.password, roles: u.roles?.map(r => ({ roleId: id(r.role_id) })) };
}

/** 按条件查询账号。 */
export async function fetchUser(p: API.PaginationParam) {
  const res = await users.listUsers({ ...pagination(p), username: p.username, name: p.name,
    status: p.status == null ? undefined : Number(p.status) });
  return result(res.items.map(userView), res.total);
}

/** 按编号读取账号。 */
export async function getUser(key: number) {
  const { item } = await users.getUser({ id: id(key) });
  if (!item) throw new Error(msg('errors.user'));
  return result(userView(item));
}

/** 新建账号。 */
export async function addUser(u: API.User) {
  return result(await users.createUser(input(u)));
}

/** 按编号更新账号。 */
export async function updateUser(key: number, u: API.User) {
  return result(await users.updateUser({ ...input(u), id: id(key) }));
}

/** 按编号删除账号。 */
export async function delUser(key: number) {
  return result(await users.deleteUser({ id: id(key) }));
}
