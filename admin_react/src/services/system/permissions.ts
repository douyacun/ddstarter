// 按服务端返回的操作精确匹配。复制需要读取源角色及创建新角色。
export function canOperate(grants: readonly string[] | undefined, module: string | undefined, action: string) {
  if (!grants || !module) return false;
  const has = (key: string) => grants.includes(module + '.' + key);
  switch (action) {
    case 'add': return has('create');
    case 'edit': return has('read') && has('update');
    case 'delete': return has('delete');
    case 'copy': return has('read') && has('create');
    default: return false;
  }
}
