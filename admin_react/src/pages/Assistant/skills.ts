import { getOption, hasOption } from '@bufbuild/protobuf';
import { file_system_v1_system } from '@ddstarter/proto/system/v1/system_pb';
import { access } from '@ddstarter/proto/common/v1/access_pb';
import { tool } from '@ddstarter/proto/mcp/v1/role_tools_pb';
import chat from '@/locales/zh-CN/chat';
import { msg, type MessageKey } from '@/i18n';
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
        text.toLowerCase().includes(keyword)
      )
  );
}

// 从业务契约识别只读卡片。这里只判断展示类型，执行权限由 API 复核。
export const queryTools = new Set<string>();
const adminTools = new Map<string, string>();
for (const service of file_system_v1_system.services) {
  for (const method of service.methods) {
    if (!hasOption(method, tool)) continue;
    const { name, description } = getOption(method, tool);
    adminTools.set(name, description);
    if (getOption(method, access).readOnly) queryTools.add(name);
  }
}

// 历史任务即使已无法再次调用，也按原操作名称显示。
export function toolLabel(name: string) {
  const id = `chat.tool.${name}`;
  if (Object.hasOwn(chat, id)) return msg(id as MessageKey);
  if (adminTools.has(name)) return adminTools.get(name)!;
  return (
    catalog().find((item) => item.name === name)?.label ?? msg('chat.tool')
  );
}
