// 共享列表权限只用于表单选项，不应因此展示另一个管理页面。
// 页面还须有对应的启用菜单，最终授权由服务端逐项核对。
export default function access(state?: {
  currentUser?: { permissions?: string[] };
  flatMenus?: Record<string, unknown>;
}) {
  const visible = (name: string) => {
    const code = "system." + name;
    return (
      !!state?.currentUser?.permissions?.includes(code + ".list") &&
      Object.hasOwn(state.flatMenus ?? {}, code)
    );
  };
  const showMenus = visible("menu");
  const showRoles = visible("role");
  const showUsers = visible("user");
  const showAssistant = !!state?.currentUser?.permissions?.includes(
    "agent.assistant.use"
  );
  const extra = {
    showLogins: visible("logins"),
    showAudits: visible("audits"),
    showSessions: visible("sessions"),
    showMembers: visible("members"),
    showSettings: visible("settings"),
    showDictionary: visible("dictionary"),
  };
  return {
    ...extra,
    showAssistant,
    showMenus,
    showRoles,
    showUsers,
    showSystem:
      Object.values(extra).some(Boolean) || showMenus || showRoles || showUsers,
  };
}
