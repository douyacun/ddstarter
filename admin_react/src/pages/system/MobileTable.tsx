import { msg } from '@/i18n';
import { EllipsisOutlined, FilterOutlined } from '@ant-design/icons';
import { useIntl, useMatch, useModel } from '@umijs/max';
import {
  Badge,
  Button,
  Descriptions,
  Drawer,
  Form,
  Input,
  Modal,
  Select,
  Space,
  type MenuProps,
  Dropdown,
} from 'antd';
import { useState, type ReactNode } from 'react';
import { canOperate } from '@/services/system/permissions';

type Section = 'user' | 'role' | 'menu';
type Filters = { username?: string; name?: string; code?: string; status?: number };

/** 手机端只提交已确认的条件，关闭抽屉丢弃未应用的修改。 */
function MobileSearch({
  section,
  params,
  onSearch,
}: {
  params: Filters;
  section: Section;
  onSearch: (params: Filters) => void;
}) {
  const intl = useIntl();
  const t = (id: string) => intl.formatMessage({ id });
  const field = (name: string) => t('pages.system.' + section + '.form.' + name);
  const [open, setOpen] = useState(false);
  const primary = section === 'user' ? 'username' : 'name';
  const secondary = section === 'user' ? 'name' : 'code';
  const [keyword, setKeyword] = useState(params[primary] ?? '');
  const filters = { [secondary]: params[secondary], status: params.status };
  const apply = (values: Filters) => {
    onSearch({ ...values, [primary]: keyword.trim() });
    setOpen(false);
  };
  return (
    <div className="mobile-table-search">
      <Input.Search
        allowClear
        placeholder={field(primary)}
        aria-label={field(primary)}
        value={keyword}
        onChange={(event) => setKeyword(event.target.value)}
        onSearch={(value) => onSearch({ ...filters, [primary]: value.trim() })}
      />
      <Badge dot={!!filters[secondary] || filters.status != null}>
        <Button aria-label={t('button.filter')} icon={<FilterOutlined />} onClick={() => setOpen(true)} />
      </Badge>
      <Drawer
        placement="bottom"
        title={t('button.filter')}
        open={open}
        onClose={() => setOpen(false)}
        destroyOnHidden
        size="min(340px, 90dvh)"
      >
        <Form layout="vertical" initialValues={filters} onFinish={apply}>
          <Form.Item name={secondary} label={field(secondary)}>
            <Input allowClear />
          </Form.Item>
          {section === 'user' && (
            <Form.Item name="status" label={field('status')}>
              <Select
                allowClear
                options={[
                  { value: 1, label: field('status.activated') },
                  { value: 0, label: field('status.freezed') },
                ]}
              />
            </Form.Item>
          )}
          <Space>
            <Button onClick={() => apply({})}>{t('button.reset')}</Button>
            <Button type="primary" htmlType="submit">
              {t('button.search')}
            </Button>
          </Space>
        </Form>
      </Drawer>
    </div>
  );
}

/** 用户、角色和菜单共用原操作授权，删除仍需明确确认。 */
export function MobileActions({
  view,
  edit,
  remove,
  delTip,
  extra,
}: {
  view: () => void;
  edit: () => void;
  remove: () => Promise<void>;
  delTip: string;
  extra?: { label: string; onClick: () => void };
}) {
  const intl = useIntl();
  const t = (id: string) => intl.formatMessage({ id });
  const { initialState } = useModel('@@initialState');
  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap?.[match?.pathname ?? ''];
  const can = (action: string) => canOperate(initialState?.currentUser?.permissions, code, action);
  const [modal, holder] = Modal.useModal();
  const items: MenuProps['items'] = [{ key: 'view', label: t('button.view'), onClick: view }];
  if (can('edit')) items.push({ key: 'edit', label: t('button.edit'), onClick: edit });
  if (extra && can('add')) items.push({ key: 'extra', ...extra });
  if (can('delete'))
    items.push({
      key: 'delete',
      danger: true,
      label: t('button.delete'),
      onClick: () => {
        modal.confirm({ title: delTip, okType: 'danger', onOk: remove });
      },
    });
  return (
    <>
      {holder}
      <Dropdown trigger={['click']} menu={{ items }} styles={{ root: { minWidth: 112 } }}>
        <Button type="text" aria-label={t('pages.table.column.operation')} icon={<EllipsisOutlined />} />
      </Dropdown>
    </>
  );
}

/** 详情仅展示列表已有的可见字段，点击按钮或树节点不触发行点击。 */
export function useRowDetails<Row>() {
  const [record, show] = useState<Row>();
  const intl = useIntl();
  const onRow = (row: Row) => ({
    onClick(event: React.MouseEvent) {
      // 下拉菜单通过 Portal 渲染，事件仍可能沿 React 组件树冒泡。
      if (!event.currentTarget.contains(event.target as Node)) return;
      if (!(event.target as HTMLElement).closest('button,a,input,[role="button"],.ant-table-row-expand-icon'))
        show(row);
    },
  });
  const drawer = (fields: (row: Row) => { label: ReactNode; children: ReactNode }[]) => (
    <Drawer
      placement="bottom"
      title={intl.formatMessage({ id: 'button.view' })}
      open={!!record}
      onClose={() => show(undefined)}
      size="min(480px, 85dvh)"
    >
      {record && <Descriptions column={1} size="small" items={fields(record)} />}
    </Drawer>
  );
  return { show, onRow, drawer };
}

/** 手机分页只读页码，保留总数和前后翻页。 */
export const mobilePagination = {
  simple: { readOnly: true },
  showSizeChanger: false,
  showTotal: (count: number) => msg('common.total', { count }),
};

/** 列表查询和只读详情沿用已有字段，权限变化时由页面销毁。 */
export function useMobileTable<Row extends API.User | API.Menu | API.Role>(
  section: Section,
  fields: (row: Row) => Record<string, ReactNode>
) {
  const intl = useIntl();
  const details = useRowDetails<Row>();
  const [params, setParams] = useState<Filters>({});
  const field = (name: string) => intl.formatMessage({ id: 'pages.system.' + section + '.form.' + name });
  const status = (row: Row) => {
    const labels = section === 'user' ? ['freezed', 'activated'] : ['disabled', 'enabled'];
    return (
      <Badge
        status={row.status === 1 ? 'success' : 'error'}
        text={field('status.' + labels[row.status === 1 ? 1 : 0])}
      />
    );
  };
  const content = (
    <>
      <MobileSearch section={section} params={params} onSearch={setParams} />
      {details.drawer((row) => {
        const values = {
          ...fields(row),
          status: status(row),
          created_at: row.created_at,
          updated_at: row.updated_at,
        };
        return Object.entries(values).map(([key, value]) => ({
          key,
          label: field(key),
          children: value === '' ? '—' : value ?? '—',
        }));
      })}
    </>
  );
  return { content, params, status, onRow: details.onRow, show: details.show };
}
