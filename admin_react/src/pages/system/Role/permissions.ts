/** 授权树节点，parents 按根到父节点排序，hasWrite 包含上级的写入风险。 */
export type Grant = {
  id: string;
  name: string;
  label: string;
  parents: string[];
  kind: 'module' | 'page' | 'action';
  hasWrite: boolean;
  children: Grant[];
};

/** 区分操作按钮与可导航节点。 */
function isAction(menu: API.Menu) {
  return menu.type === 'button';
}

// 服务端目录和页面都使用 page。根据子节点区分目录，顶级独立页面保留自己的访问权。
export function grantTree(menus: API.Menu[], parents: Grant[] = []): Grant[] {
  return menus.flatMap((menu) => {
    // 顶层页面可能由服务端从缺失上级的历史菜单提升而来。
    if (!menu.id || menu.status !== 1 || (!parents.length && isAction(menu)))
      return [];
    const items = menu.children || [];
    const name = menu.name || menu.code || String(menu.id);
    const node: Grant = {
      id: String(menu.id),
      name,
      label: [...parents.map((p) => p.name), name].join(' / '),
      parents: parents.map((p) => p.id),
      kind: isAction(menu)
        ? 'action'
        : items.some((c) => !isAction(c)) ||
            (menu.path === '/' && !items.length)
          ? 'module'
          : 'page',
      // 选择页面时也会补齐上级，任何一级可能写入都必须单独确认。
      hasWrite: menu.has_write !== false || parents.some((p) => p.hasWrite),
      children: [],
    };
    node.children = grantTree(items, [...parents, node]);
    return node.kind === 'module' && !node.children.length ? [] : [node];
  });
}

/** 按父节点优先顺序展开，保留原节点引用。 */
export function flatten(nodes: Grant[]): Grant[] {
  return nodes.flatMap((n) => [n, ...flatten(n.children)]);
}

/** 从原始角色提取全部菜单编号，包含当前不可见的历史绑定。 */
export function roleIds(role?: API.Role) {
  return new Set((role?.menus || []).map((m) => String(m.menu_id)));
}

/** 同时匹配种子角色编号与编码，避免误认同名角色。 */
export function isBuiltinAdmin(role?: API.Role) {
  return role?.id === 1 && role.code === 'admin';
}

/** 批量授权只纳入不含写操作的页面。 */
export function bulkPages(nodes: Grant[]) {
  return nodes.filter((n) => n.kind === 'page' && !n.hasWrite);
}

// 只修改本次触达的分支，不能用全部可见节点重建旧角色，否则会丢失停用项或扩大历史权限。
export function toggleGrant(
  all: Grant[],
  current: Set<string>,
  node: Grant,
  checked: boolean,
) {
  const next = new Set(current);
  const branch = flatten([node]);
  if (checked) {
    const targets = node.kind === 'module' ? bulkPages(branch) : [node];
    for (const target of targets) {
      next.add(target.id);
      for (const id of target.parents) next.add(id);
    }
  } else {
    for (const child of branch) {
      next.delete(child.id);
    }
  }
  // 移除最后一个依赖项才清理相应目录。
  if (!checked) {
    for (const id of [...node.parents].reverse()) {
      const parent = all.find((item) => item.id === id);
      if (
        parent?.kind === 'module' &&
        !all.some(
          (item) =>
            item.kind !== 'module' &&
            item.parents.includes(id) &&
            next.has(item.id),
        )
      )
        next.delete(id);
    }
  }
  return next;
}

/** 按原始和待保存的编号集合计算新增与移除明细。 */
export function changes(
  nodes: Grant[],
  before: Set<string>,
  after: Set<string>,
) {
  return {
    added: nodes.filter((n) => after.has(n.id) && !before.has(n.id)),
    removed: nodes.filter((n) => before.has(n.id) && !after.has(n.id)),
  };
}

// 目录和页面均可直接挂按钮。每个操作只交给直接上级展示，避免嵌套目录重复渲染。
export function permissionRows(root: Grant, visible: (node: Grant) => boolean) {
  return flatten([root]).flatMap((owner) => {
    if (owner.kind === 'action') return [];
    const buttons = owner.children.filter(
      (child) => child.kind === 'action' && visible(child),
    );
    return buttons.length || (owner.kind === 'page' && visible(owner))
      ? [{ owner, buttons }]
      : [];
  });
}
