/** 菜单接口返回完整树，名称和编码须在同一节点命中，并保留该节点的祖先。 */
export function filterMenus(rows: API.Menu[], filters: Pick<API.Menu, 'name' | 'code'>): API.Menu[] {
  const name = filters.name?.trim().toLowerCase() || '';
  const code = filters.code?.trim().toLowerCase() || '';
  if (!name && !code) return rows;
  return rows.flatMap((row) => {
    const children = filterMenus(row.children || [], filters);
    const hit =
      (row.name || '').toLowerCase().includes(name) && (row.code || '').toLowerCase().includes(code);
    return hit || children.length ? [{ ...row, children: children.length ? children : undefined }] : [];
  });
}

/** 只在查询时展开命中路径，清空条件后由用户控制树节点。 */
export function parentKeys(rows: API.Menu[]): number[] {
  return rows.flatMap((row) =>
    row.children?.length && row.id != null ? [row.id, ...parentKeys(row.children)] : []
  );
}

/** 只为展示树翻译完整编码，编辑表单仍按 ID 读取原始名称。 */
export function menuLabels(
  rows: API.Menu[],
  messages: Readonly<Record<string, unknown>>,
  parent = 'menu',
): API.Menu[] {
  return rows.map((row) => {
    const key = parent && row.code ? parent + '.' + row.code : '';
    const common = row.type === 'button' && ['menu.system.menu', 'menu.system.user', 'menu.system.role'].includes(parent);
    const label = messages[key] ?? (common ? messages['button.' + row.code] : undefined);
    return {
      ...row,
      name: typeof label === 'string' ? label : row.name,
      children: row.children && menuLabels(row.children, messages, key),
    };
  });
}
