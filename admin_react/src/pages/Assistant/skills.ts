import { msg } from '@/i18n';
// 只为已知操作提供输入模板，工具执行和审批仍由服务端处理。
const catalog = () => [
  {
    name: 'read_role',
    command: 'role',
    label: msg('chat.readRole'),
    description: msg('chat.readHint'),
    prompt: msg('chat.readPrompt') + ' ',
  },
  {
    name: 'draft_role_menus',
    command: 'draft',
    label: msg('chat.draftRole'),
    description: msg('chat.draftHint'),
    prompt: msg('chat.draftPrompt') + ' ',
  },
];

// 未授权、未配置或未知操作不出现在技能菜单中。
export function availableSkills(actions: string[], query = '') {
  const keyword = query.trim().toLowerCase();
  return catalog().filter(
    (item) =>
      actions.includes(item.name) &&
      [item.command, item.label, item.description].some((text) =>
        text.toLowerCase().includes(keyword),
      ),
  );
}

// 历史任务即使已无法再次调用，也按原操作名称显示。
export function toolLabel(name: string) {
  return catalog().find((item) => item.name === name)?.label ?? msg('chat.tool');
}
