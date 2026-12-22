import { useIntl } from '@umijs/max';
import { msg } from '@/i18n';
import { DownOutlined, RightOutlined, SearchOutlined } from '@ant-design/icons';
import {
  Button,
  Checkbox,
  Empty,
  Flex,
  Grid,
  Input,
  Modal,
  Select,
  Space,
  Typography,
  theme,
} from 'antd';
import { useState } from 'react';
import {
  bulkPages,
  flatten,
  type Grant,
  permissionRows,
  toggleGrant,
} from '../permissions';

type Props = {
  roots: Grant[];
  selected: Set<string>;
  onChange: (next: Set<string>) => void;
};

/** 展示角色授权树，选择变更通过回调交给上层保存。 */
export default function MenuTree({ roots, selected, onChange }: Props) {
  useIntl();
  const { token } = theme.useToken();
  const [modal, holder] = Modal.useModal();
  const [query, setQuery] = useState('');
  const [only, setOnly] = useState(false);
  const [scope, setScope] = useState('');
  const [closed, setClosed] = useState<string[]>([]);
  const wide = Grid.useBreakpoint().md;
  const has = (node: Grant) => selected.has(node.id);
  const all = flatten(roots);
  const pages = all.filter((n) => n.kind === 'page' && has(n));
  const actions = all.filter((n) => n.kind === 'action' && has(n));
  const missing = all.filter(
    (n) => has(n) && n.parents.some((id) => !selected.has(id)),
  );
  const keyword = query.trim().toLowerCase();
  const visible = (n: Grant) =>
    (!only || has(n)) && n.label.toLowerCase().includes(keyword);
  const groups = roots
    .filter((root) => !scope || root.id === scope)
    .map((root) => ({
      root,
      rows: permissionRows(root, visible),
    }))
    .filter((g) => g.rows.length);
  const options = [
    { value: '', label: msg('permissions.all') },
    ...roots.map((n) => ({ value: n.id, label: n.name })),
  ];
  const change = (n: Grant, checked: boolean, clearModule = false) => {
    // 撤销批选仅移除对应页面和依赖操作；清空模块才包括单独授权。
    const next =
      n.kind === 'module' && !checked && !clearModule
        ? bulkPages(flatten([n])).reduce(
            (ids, page) => toggleGrant(all, ids, page, false),
            selected,
          )
        : toggleGrant(all, selected, n, checked);
    const bundled = all.filter(
      (item) =>
        item.kind !== 'action' &&
        item.hasWrite &&
        (item.kind === 'page' || n.parents[n.parents.length - 1] === item.id) &&
        next.has(item.id) &&
        !has(item),
    );
    if (checked && bundled.length) {
      modal.confirm({
        title: msg('permissions.write'),
        content: bundled.map((page) => (
          <p key={page.id}>{msg('permissions.writeConfirm', { name: page.label })}</p>
        )),
        okText: msg('permissions.grant'),
        cancelText: msg('common.cancel'),
        onOk: () => onChange(next),
      });
      return;
    }
    const removed = all.filter(
      (item) => has(item) && !next.has(item.id) && item.kind !== 'module',
    );
    if (
      !checked &&
      (n.kind === 'module' || removed.some((item) => item.id !== n.id))
    ) {
      modal.confirm({
        title: msg('permissions.revokeConfirm', { name: n.name }),
        content: (
          <div style={{ maxHeight: '40vh', overflow: 'auto' }}>
            {removed.map((item) => (
              <div key={item.id}>{item.label}</div>
            ))}
          </div>
        ),
        okText: msg('permissions.revoke'),
        cancelText: msg('permissions.keep'),
        okButtonProps: { danger: true },
        onOk: () => onChange(next),
      });
    } else onChange(next);
  };
  const line = `1px solid ${token.colorBorderSecondary}`;
  const expanded = groups.some(({ root }) => !closed.includes(root.id));
  return (
    <>
      {holder}
      <Flex wrap gap={12} align="center" justify="space-between">
        <Typography.Text strong>{msg('permissions.title')}</Typography.Text>
        <Typography.Text type="secondary" aria-live="polite">
          {msg('permissions.selected', { pages: pages.length, actions: actions.length })}
        </Typography.Text>
      </Flex>
      <Flex
        wrap
        gap={12}
        align="center"
        justify="space-between"
        style={{ marginBlock: 12 }}
      >
        <Input
          value={query}
          allowClear
          aria-label={msg('permissions.search')}
          prefix={<SearchOutlined />}
          placeholder={msg('permissions.searchHint')}
          style={{ flex: wide ? '1 1 220px' : '1 1 100%' }}
          onChange={(e) => {
            setQuery(e.target.value);
            setScope('');
            setClosed([]);
          }}
        />
        <Checkbox
          checked={only}
          onChange={(e) => {
            setOnly(e.target.checked);
            setClosed([]);
          }}
        >
          {msg('permissions.selectedOnly')}
        </Checkbox>
        <Button
          type="link"
          onClick={() =>
            setClosed(expanded ? groups.map((g) => g.root.id) : [])
          }
        >
          {expanded ? msg('permissions.collapseAll') : msg('permissions.expandAll')}
        </Button>
      </Flex>
      {missing.length > 0 && (
        <Typography.Paragraph type="warning">
          {msg('permissions.missing')}
          {missing.map((n) => n.label).join('、')}
        </Typography.Paragraph>
      )}
      {!wide && (
        <Select
          aria-label={msg('permissions.select')}
          style={{ width: '100%', marginBottom: 8 }}
          value={scope}
          options={options}
          onChange={(v) => {
            setScope(v);
            setQuery('');
            setClosed([]);
          }}
        />
      )}
      <div
        style={{
          display: 'flex',
          border: line,
          borderRadius: token.borderRadiusLG,
          overflow: 'hidden',
        }}
      >
        {wide && (
          <nav
            aria-label={msg('permissions.module')}
            style={{
              width: 174,
              flexShrink: 0,
              borderRight: line,
              padding: 8,
              overflowY: 'auto',
              maxHeight: '54vh',
            }}
          >
            {options.map((o) => (
              <Button
                block
                key={o.value}
                type="text"
                aria-pressed={scope === o.value}
                style={{
                  justifyContent: 'start',
                  height: 'auto',
                  minHeight: 36,
                  whiteSpace: 'normal',
                  textAlign: 'left',
                  ...(scope === o.value
                    ? {
                        background: token.colorPrimaryBg,
                        color: token.colorPrimaryText,
                      }
                    : {}),
                }}
                onClick={() => {
                  setScope(o.value);
                  setClosed([]);
                  setQuery('');
                }}
              >
                {o.label}
              </Button>
            ))}
          </nav>
        )}
        <div
          key={`${scope}:${query}:${only}`}
          style={{
            flex: 1,
            minWidth: 0,
            maxHeight: wide ? '54vh' : undefined,
            overflowY: 'auto',
            overflowWrap: 'anywhere',
          }}
        >
          {!groups.length && (
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={only ? msg('permissions.emptySelection') : msg('permissions.empty')}
            />
          )}
          {groups.map(({ root, rows }) => {
            const collapsed = closed.includes(root.id);
            const group = root.kind === 'module';
            const members = flatten([root]);
            const eligible = bulkPages(members);
            const checked =
              eligible.length > 0 &&
              eligible.every(
                (n) => has(n) && n.parents.every((id) => selected.has(id)),
              );
            const some = members.some(has);
            const bulk = group && !keyword && !only;
            return (
              <section key={root.id} style={{ borderBottom: line }}>
                <Flex
                  align="center"
                  gap={8}
                  wrap
                  style={{
                    padding: '8px 12px',
                    background: token.colorFillQuaternary,
                  }}
                >
                  <Button
                    size="small"
                    type="text"
                    aria-label={(collapsed ? msg('permissions.expand') : msg('permissions.collapse')) + root.name}
                    aria-expanded={!collapsed}
                    icon={collapsed ? <RightOutlined /> : <DownOutlined />}
                    onClick={() =>
                      setClosed(
                        collapsed
                          ? closed.filter((id) => id !== root.id)
                          : [...closed, root.id],
                      )
                    }
                  />
                  {group ? (
                    <Typography.Text strong>{root.name}</Typography.Text>
                  ) : (
                    <Checkbox
                      checked={has(root)}
                      onChange={(e) => change(root, e.target.checked)}
                    >
                      <strong>{root.name}</strong>
                      {root.hasWrite && (
                        <Typography.Text
                          type="warning"
                          style={{ whiteSpace: 'nowrap' }}
                        >
                          {msg('permissions.includesWrite')}
                        </Typography.Text>
                      )}
                    </Checkbox>
                  )}
                  {bulk && eligible.length > 0 && (
                    <Checkbox
                      style={{ marginInlineStart: 'auto' }}
                      checked={checked}
                      indeterminate={eligible.some(has) && !checked}
                      onChange={(e) => change(root, e.target.checked)}
                    >
                      {msg('permissions.selectRead')}
                    </Checkbox>
                  )}
                  {bulk && some && (
                    <Button
                      size="small"
                      type="link"
                      danger
                      onClick={() => change(root, false, true)}
                    >
                      {msg('permissions.clear')}
                    </Button>
                  )}
                </Flex>
                {!collapsed &&
                  rows.map(({ owner: row, buttons }) => {
                    if (!group && !buttons.length) return null;
                    return (
                      <Flex
                        key={row.id}
                        vertical={!wide}
                        gap={12}
                        align={wide ? 'start' : undefined}
                        style={{ padding: '14px 18px', borderTop: line }}
                      >
                        {row.kind === 'module' && (
                          <Typography.Text
                            strong
                            style={{ flex: wide ? '0 0 184px' : undefined }}
                          >
                            {row.id === root.id
                              ? msg('permissions.actions')
                              : row.label + ' ' + msg('permissions.suffix')}
                          </Typography.Text>
                        )}
                        {group && row.kind === 'page' && (
                          <Checkbox
                            style={{ flex: wide ? '0 0 184px' : undefined }}
                            checked={has(row)}
                            onChange={(e) => change(row, e.target.checked)}
                          >
                            {row.parents.length === 1 ? row.name : row.label}
                            {row.hasWrite && (
                              <Typography.Text
                                type="warning"
                                style={{ whiteSpace: 'nowrap' }}
                              >
                                {msg('permissions.includesWrite')}
                              </Typography.Text>
                            )}
                          </Checkbox>
                        )}
                        <Space wrap size={[16, 10]}>
                          {buttons.map((action) => (
                            <Checkbox
                              key={action.id}
                              checked={has(action)}
                              onChange={(e) => change(action, e.target.checked)}
                            >
                              {action.name}
                            </Checkbox>
                          ))}
                          {!row.children.length && group && !row.hasWrite && (
                            <Typography.Text type="secondary">
                              {msg('permissions.pageOnly')}
                            </Typography.Text>
                          )}
                        </Space>
                      </Flex>
                    );
                  })}
              </section>
            );
          })}
        </div>
      </div>
      <Typography.Paragraph type="secondary" style={{ marginTop: 8 }}>
        {msg('permissions.bulk')}
      </Typography.Paragraph>
    </>
  );
}
