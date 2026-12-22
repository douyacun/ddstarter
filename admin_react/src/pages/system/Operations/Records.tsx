import { msg } from '@/i18n';
import { useEffect, useId, useState, type ReactNode } from 'react';
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Modal,
  Grid,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
  message,
  type TableColumnsType,
} from 'antd';
import { mobilePagination, useRowDetails } from '../MobileTable';
import { EllipsisOutlined, ReloadOutlined } from '@ant-design/icons';
import { numberOf } from '@/services/system/rpc';

type Query = { keyword: string; page: { number: number; size: number } };
type Confirm = (text: string, run: () => Promise<unknown>) => Promise<void>;
type Field<Row> = {
  title: string;
  dataIndex?: keyof Row & string;
  render: (value: unknown, row: Row) => ReactNode;
};
type Props<Row, Values> = {
  mobileColumns: TableColumnsType<Row>;
  description: string;
  width?: number;
  list: (request: Query, options: { signal: AbortSignal }) => Promise<{ items: Row[]; total: bigint }>;
  columns: Field<Row>[];
  action?: (row: Row, confirm: Confirm) => ReactNode;
  editor?: {
    name: string;
    fields: ReactNode;
    save: (row: Row, values: Values, confirm: Confirm) => Promise<void>;
  };
};

export const required = [{ required: true, whitespace: true, get message() { return msg('common.required'); } }];
export const enabledColumn = {
  get title() { return msg('common.status'); },
  dataIndex: 'enabled' as const,
  render: (enabled: unknown) => (
    <Tag color={enabled ? 'success' : 'default'}>{enabled ? msg('common.enable') : msg('common.inactive')}</Tag>
  ),
};

/** 普通文本列统一展示缺失值，字段名由当前响应类型约束。 */
export function columns<Row>(fields: Partial<Record<keyof Row & string, string>>): Field<Row>[] {
  return (Object.keys(fields) as (keyof Row & string)[]).map((key) => ({
    title: fields[key]!,
    dataIndex: key,
    render: (v: unknown) => (v ? String(v) : '—'),
  }));
}

/** 运营列表共用查询、分页和写入确认，页面只提供当前记录类型对应的列和操作。 */
export default function Records<Row extends { id: bigint }, Values extends object = never>({
  description,
  mobileColumns,
  width = 870,
  list,
  columns,
  action,
  editor,
}: Props<Row, Values>) {
  const formId = useId();
  const details = useRowDetails<Row>();
  const [modal, holder] = Modal.useModal();
  const [rows, setRows] = useState<Row[]>([]);
  const [total, setTotal] = useState(0);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [saving, setSaving] = useState(false);
  const [edit, setEdit] = useState<Row>();
  const [query, setQuery] = useState<Query>({
    keyword: '',
    page: { number: 1, size: 10 },
  });
  const { number, size } = query.page;
  const refresh = () => setQuery((prev) => ({ ...prev }));
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setBusy(true);
    setFailed(false);
    list(query, { signal })
      .then((result) => {
        if (signal.aborted) return;
        const count = numberOf(result.total);
        const last = Math.max(1, Math.ceil(count / size));
        if (!result.items.length && number > last) {
          setQuery({ ...query, page: { number: last, size } });
          return;
        }
        setRows(result.items);
        setTotal(count);
      })
      .catch(() => {
        if (!signal.aborted) {
          setRows([]);
          setTotal(0);
          setFailed(true);
        }
      })
      .finally(() => {
        if (!signal.aborted) setBusy(false);
      });
    return () => controller.abort();
  }, [list, query, number, size]);

  // 写入只在用户确认后执行一次。列表刷新失败只能重查。
  const confirm: Confirm = async (text, run) => {
    if (
      !(await modal.confirm({
        title: msg('records.confirm'),
        content: text,
        okText: msg('common.confirm'),
        cancelText: msg('common.cancel'),
      }))
    )
      return;
    setSaving(true);
    try {
      await run();
      message.success(msg('records.done'));
      setEdit(undefined);
      details.show(undefined);
      refresh();
    } catch {
      /* 由统一拦截器提示，保留编辑内容。 */
    } finally {
      setSaving(false);
    }
  };
  const compact = Grid.useBreakpoint().md === false;
  const cols: TableColumnsType<Row> = compact ? [...mobileColumns] : [...columns];
  if (compact) {
    cols.push({
      title: msg('records.details'), width: 68,
      render: (_, row) => (
        <Button type="text" aria-label={msg('records.view')} icon={<EllipsisOutlined />} onClick={() => details.show(row)} />
      ),
    });
  } else if (editor || action)
    cols.push({
      title: msg('common.action'),
      fixed: 'right',
      width: 150,
      render: (_, row) => (
        <Space>
          {editor && (
            <Button type="link" onClick={() => setEdit(row)}>
              {msg('common.edit')}
            </Button>
          )}
          {action?.(row, confirm)}
        </Space>
      ),
    });
  return (
    <>
      {holder}
      {compact && details.drawer((row) => {
        const items = columns.map(({ title, dataIndex, render }) => ({
          label: title,
          children: render(dataIndex ? row[dataIndex] : undefined, row),
        }));
        const operation = editor ? (
          <Button onClick={() => { details.show(undefined); setEdit(row); }}>{msg('common.edit')}</Button>
        ) : action?.(row, confirm);
        if (operation) items.push({ label: msg('common.action'), children: operation });
        return items;
      })}
      <Card>
        <Space orientation="vertical" size={compact ? 8 : 18} style={{ width: '100%' }}>
          <Typography.Text type="secondary">{description}</Typography.Text>
          <div className={compact ? 'mobile-table-search' : undefined} style={{ display: 'flex', gap: 8 }}>
            <Input.Search
              allowClear
              placeholder={msg('records.search')}
              style={{ maxWidth: compact ? undefined : 280, minWidth: 0 }}
              onSearch={(keyword) => setQuery({ keyword, page: { number: 1, size } })}
            />
            <Button aria-label={msg('common.refresh')} icon={<ReloadOutlined />} loading={busy} onClick={refresh}>
              {!compact && msg('common.refresh')}
            </Button>
          </div>
          {failed && (
            <Alert showIcon type="error" title={msg('records.loadError')} />
          )}
          <Table<Row>
            rowKey={(r) => String(r.id)}
            loading={busy}
            dataSource={rows}
            columns={cols}
            onRow={compact ? details.onRow : undefined}
            scroll={compact ? undefined : { x: width }}
            pagination={{
              current: number,
              pageSize: size,
              total,
              showTotal: (count) => msg('common.total', { count }),
              showSizeChanger: true,
              ...(compact && mobilePagination),
              onChange: (next, nextSize) =>
                setQuery({
                  ...query,
                  page: {
                    number: nextSize === size ? next : 1,
                    size: nextSize,
                  },
                }),
            }}
          />
        </Space>
      </Card>
      {editor && edit && (
        <Modal className="system-editor"
          open
          title={msg('records.edit', { item: editor.name })}
          okText={msg('common.save')}
          cancelText={msg('common.cancel')}
          confirmLoading={saving}
          onCancel={() => {
            if (!saving) setEdit(undefined);
          }}
          okButtonProps={{ htmlType: 'submit', form: formId }}
        >
          <Form<Values>
            id={formId}
            layout="vertical"
            initialValues={edit}
            onFinish={(values) => !saving && editor.save(edit, values, confirm)}
          >
            {editor.fields}
            <Form.Item name="enabled" label={msg('common.enable')} valuePropName="checked">
              <Switch />
            </Form.Item>
          </Form>
        </Modal>
      )}
    </>
  );
}
