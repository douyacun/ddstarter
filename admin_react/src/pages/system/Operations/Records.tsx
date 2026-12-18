import { useEffect, useId, useState, type ReactNode } from 'react';
import { PageContainer } from '@ant-design/pro-components';
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Modal,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
  message,
  type TableColumnsType,
} from 'antd';
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons';
import { numberOf } from '@/services/system/rpc';

type Query = { keyword: string; page: { number: number; size: number } };
type Confirm = (text: string, run: () => Promise<unknown>) => Promise<void>;
type Props<Row, Values> = {
  title: string;
  description: string;
  width?: number;
  list: (request: Query, options: { signal: AbortSignal }) => Promise<{ items: Row[]; total: bigint }>;
  columns: TableColumnsType<Row>;
  action?: (row: Row, confirm: Confirm) => ReactNode;
  editor?: {
    name: string;
    create: boolean;
    fields: (row?: Row) => ReactNode;
    save: (row: Row | undefined, values: Values, confirm: Confirm) => Promise<void>;
  };
};

export const required = [{ required: true, whitespace: true, message: '请填写此项' }];
export const enabledColumn = {
  title: '状态',
  dataIndex: 'enabled',
  render: (enabled: boolean) => (
    <Tag color={enabled ? 'success' : 'default'}>{enabled ? '启用' : '停用'}</Tag>
  ),
};

/** 普通文本列统一展示缺失值，字段名由当前响应类型约束。 */
export function columns<Row>(fields: Partial<Record<keyof Row & string, string>>): TableColumnsType<Row> {
  return Object.keys(fields).map((key) => ({
    title: fields[key as keyof Row & string],
    dataIndex: key,
    render: (v: unknown) => (v ? String(v) : '—'),
  }));
}

/** 运营列表共用查询、分页和写入确认，页面只提供当前记录类型对应的列和操作。 */
export default function Records<Row extends { id: bigint }, Values extends object = never>({
  title,
  description,
  width = 870,
  list,
  columns,
  action,
  editor,
}: Props<Row, Values>) {
  const formId = useId();
  const [modal, holder] = Modal.useModal();
  const [rows, setRows] = useState<Row[]>([]);
  const [total, setTotal] = useState(0);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [saving, setSaving] = useState(false);
  const [edit, setEdit] = useState<Row | 'new'>();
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
        title: '请确认操作',
        content: text,
        okText: '确认执行',
        cancelText: '取消',
      }))
    )
      return;
    setSaving(true);
    try {
      await run();
      message.success('操作已完成');
      setEdit(undefined);
      refresh();
    } catch {
      /* 由统一拦截器提示，保留编辑内容。 */
    } finally {
      setSaving(false);
    }
  };
  const cols = [...columns];
  if (editor || action)
    cols.push({
      title: '操作',
      fixed: 'right',
      width: 150,
      render: (_, row) => (
        <Space>
          {editor && (
            <Button type="link" onClick={() => setEdit(row)}>
              编辑
            </Button>
          )}
          {action?.(row, confirm)}
        </Space>
      ),
    });
  const row = edit === 'new' ? undefined : edit;
  return (
    <PageContainer title={title} subTitle={'共 ' + total + ' 条'}>
      {holder}
      <Card>
        <Space orientation="vertical" size={18} style={{ width: '100%' }}>
          <Typography.Text type="secondary">{description}</Typography.Text>
          <Space wrap>
            <Input.Search
              allowClear
              placeholder="输入关键词搜索"
              style={{ width: 280 }}
              onSearch={(keyword) => setQuery({ keyword, page: { number: 1, size } })}
            />
            <Button icon={<ReloadOutlined />} loading={busy} onClick={refresh}>
              刷新
            </Button>
            {editor?.create && (
              <Button type="primary" icon={<PlusOutlined />} onClick={() => setEdit('new')}>
                新增{editor.name}
              </Button>
            )}
          </Space>
          {failed && (
            <Alert showIcon type="error" title="列表加载失败，请刷新。已成功提交的操作无需重复执行。" />
          )}
          <Table<Row>
            rowKey={(r) => String(r.id)}
            loading={busy}
            dataSource={rows}
            columns={cols}
            scroll={{ x: width }}
            pagination={{
              current: number,
              pageSize: size,
              total,
              showSizeChanger: true,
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
        <Modal
          open
          title={(row ? '编辑' : '新增') + editor.name}
          okText="保存"
          cancelText="取消"
          confirmLoading={saving}
          onCancel={() => {
            if (!saving) setEdit(undefined);
          }}
          okButtonProps={{ htmlType: 'submit', form: formId }}
        >
          <Form<Values>
            id={formId}
            layout="vertical"
            initialValues={row ?? { enabled: true }}
            onFinish={(values) => !saving && editor.save(row, values, confirm)}
          >
            {editor.fields(row)}
            <Form.Item name="enabled" label="启用" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Form>
        </Modal>
      )}
    </PageContainer>
  );
}
