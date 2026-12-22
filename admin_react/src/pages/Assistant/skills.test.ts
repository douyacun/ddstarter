/** @jest-environment node */
import { availableSkills, toolLabel } from './skills';

test('技能只列出入口有权使用的操作', () => {
  expect(availableSkills(['unknown'])).toHaveLength(0);
  expect(availableSkills(['read_role'], 'draft')).toHaveLength(0);
  expect(availableSkills(['read_role'], 'ROLE')[0].label).toBe('查询角色权限');
  expect(availableSkills(['draft_role_menus'], '草案')[0].command).toBe(
    'draft',
  );
  expect(toolLabel('unknown')).toBe('工具调用');
});
