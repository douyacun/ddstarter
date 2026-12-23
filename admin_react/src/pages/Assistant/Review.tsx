import { Alert, Button, Form, Input, Modal, Space, Table, message } from 'antd';
import { useEffect, useState } from 'react';
import { getLocale } from '@umijs/max';
import { msg, type MessageKey } from '@/i18n';
import { HOST } from '@/services';
import { getCaptchaId, getCaptchaImageURL } from '@/services/system/login';
import { Util } from '@/utils';
import chat from '@/locales/zh-CN/chat';
import { toolLabel } from './skills';

type Row = Record<string, unknown>;
const field = (key: string) => Object.hasOwn(chat, 'chat.field.' + key) ? msg(('chat.field.' + key) as MessageKey) : key;

// 只以文本展示字段值，空集合明确显示，避免误把清空关联看成未提交。
function display(v: unknown, key: string): string {
  if (typeof v === 'boolean')
    return msg(v ? 'chat.field.yes' : 'chat.field.no');
  if (key === 'status' && (v === 0 || v === 1))
    return msg(v ? 'common.enable' : 'common.inactive');
  if (key === 'expires_at' && Number(v) > 0)
    return new Date(Number(v) * 1000).toLocaleString(getLocale());
  if (Array.isArray(v))
    return v.map((item) => display(item, key)).join(' · ') || '[]';
  if (v && typeof v === 'object')
    return Object.entries(v)
      .map(([k, x]) => field(k) + ' ' + display(x, k))
      .join(' / ');
  return String(v ?? '') || '—';
}

function Fields({ row }: { row: Row }) {
  return (
    <dl
      style={{
        display: 'grid',
        gridTemplateColumns: 'minmax(0, 32%) minmax(0, 1fr)',
        gap: 6,
        overflowWrap: 'anywhere',
      }}
    >
      {Object.entries(row).flatMap(([k, v]) => [
        <dt key={'key-' + k}>{field(k)}</dt>,
        <dd key={'value-' + k} style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
          {display(v, k)}
        </dd>,
      ])}
    </dl>
  );
}

/** 查询卡片只投影数据，单元格不解析 HTML、链接或操作。 */
export function AdminQuery({
  value,
}: {
  value: { tool: string; result: string };
}) {
  const { items, total, item, ...rest } = JSON.parse(value.result);
  const rows: Row[] = Array.isArray(items) ? items : [];
  const keys = Object.keys(rows[0] ?? {});
  return (
    <div style={{ minWidth: 0, maxWidth: '100%' }}>
      <strong>{toolLabel(value.tool)}</strong>
      {total !== undefined && (
        <div>{msg('common.total', { count: total })}</div>
      )}
      {Array.isArray(items) ? (
        <Table<Row>
          size="small"
          dataSource={rows}
          rowKey="id"
          scroll={{ x: 'max-content', y: 300 }}
          pagination={false}
          locale={{ emptyText: msg('chat.emptyResults') }}
          columns={keys.map((k) => ({
            key: k,
            title: field(k),
            dataIndex: k,
            render: (v) => (
              <div
                style={{
                  maxWidth: 240,
                  whiteSpace: 'pre-wrap',
                  overflowWrap: 'anywhere',
                }}
              >
                {display(v, k)}
              </div>
            ),
          }))}
        />
      ) : (
        <Fields row={{ ...item, ...rest }} />
      )}
    </div>
  );
}

type Change = { tool: string; before?: Row; after: Row & { item?: Row } };
function parseChange(summary: string): Change | undefined {
  try {
    const v = JSON.parse(summary);
    if (typeof v.tool === 'string' && v.after && typeof v.after === 'object')
      return v;
  } catch {
    /* 菜单快捷操作使用纯文本摘要。 */
  }
  return undefined;
}

type Props = {
  summary: string;
  expires: number;
  busy: boolean;
  onClose: () => void;
  decide: (approve: boolean, headers?: Headers) => Promise<void>;
};

/** 口令只在当前弹窗内存中存在，关闭销毁，确认时加密后直接提交 API。 */
export function Review({ summary, expires, busy, onClose, decide }: Props) {
  const change = parseChange(summary);
  const tool = change?.tool ?? 'draft_role_menus';
  const verify = ![
    'draft_logout',
    'draft_update_current_user',
    'draft_save_dictionary',
  ].includes(tool);
  const required =
    ['draft_create_user', 'draft_change_password'].includes(tool) ||
    (tool === 'draft_save_member' && !change?.after.item?.id);
  const next =
    required || ['draft_update_user', 'draft_save_member'].includes(tool);
  const [captcha, setCaptcha] = useState({ id: '', url: '' });
  const [sending, setSending] = useState(false);
  const [form] = Form.useForm();
  const refresh = async () => {
    form.resetFields(['code']);
    setCaptcha({ id: '', url: '' });
    try {
      const id = (await getCaptchaId()).data.captcha_id;
      setCaptcha({ id, url: HOST + getCaptchaImageURL(id) });
    } catch {
      message.error(msg('chat.verificationFailed'));
    }
  };
  useEffect(() => {
    if (verify) void refresh();
  }, []);
  const submit = async (v: {
    password: string;
    code: string;
    next?: string;
  }) => {
    if (sending || busy || Date.now() >= expires) return;
    setSending(true);
    try {
      const headers = new Headers();
      if (verify) {
        headers.set('X-Approval-Captcha', captcha.id);
        headers.set('X-Approval-Code', v.code);
        headers.set(
          'X-Approval-Password',
          await Util.encryptPassword(v.password)
        );
        if (v.next)
          headers.set('X-Approval-Next', await Util.encryptPassword(v.next));
      }
      await decide(true, headers);
    } catch {
      message.error(msg('chat.verificationFailed'));
    } finally {
      setSending(false);
    }
  };
  return (
    <Modal
      open
      title={toolLabel(tool)}
      onCancel={onClose}
      mask={{ closable: !sending }}
      closable={!sending}
      keyboard={!sending}
      styles={{ body: { maxHeight: '62dvh', overflowY: 'auto' } }}
      footer={
        <Space wrap>
          <Button disabled={sending} onClick={onClose}>
            {msg('chat.later')}
          </Button>
          <Button disabled={sending || busy} onClick={() => decide(false)}>
            {msg('chat.reject')}
          </Button>
          <Button
            type="primary"
            loading={sending}
            disabled={busy || expires <= Date.now() || (verify && !captcha.id)}
            onClick={() => form.submit()}
          >
            {msg('common.confirm')}
          </Button>
        </Space>
      }
    >
      {change ? (
        <>
          {(change.after.remove || tool.startsWith('draft_delete_')) && (
            <Alert type="warning" title={msg('chat.remove')} />
          )}
          {change.before && (
            <>
              <strong>{msg('chat.before')}</strong>
              <Fields row={(change.before.item as Row) ?? change.before} />
            </>
          )}
          {Object.keys(change.after).length > 0 && (
            <>
              <strong>{msg('chat.after')}</strong>
              <Fields row={change.after.item ?? change.after} />
            </>
          )}
        </>
      ) : (
        <p>{summary}</p>
      )}
      <p>
        {msg('chat.expires', {
          time: new Date(expires).toLocaleString(getLocale()),
        })}
      </p>
      <Form form={form} layout="vertical" onFinish={submit} autoComplete="off">
        {verify && (
          <>
            <Form.Item
              name="password"
              label={msg('chat.verify')}
              rules={[{ required: true, message: msg('chat.verify') }]}
            >
              <Input.Password autoComplete="current-password" />
            </Form.Item>
            {next && (
              <Form.Item
                name="next"
                label={msg(required ? 'chat.nextPassword' : 'chat.optional')}
                rules={[
                  {
                    validator: (_, v) => {
                      const size = new TextEncoder().encode(v || '').length;
                      return (!required && !size) ||
                        (size >= 8 && size <= 72 && v.trim())
                        ? Promise.resolve()
                        : Promise.reject(Error(msg('chat.invalidPassword')));
                    },
                  },
                ]}
              >
                <Input.Password autoComplete="new-password" />
              </Form.Item>
            )}
            <Form.Item label={msg('chat.captcha')} required>
              <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                <Form.Item
                  name="code"
                  noStyle
                  rules={[{ required: true, message: msg('chat.captcha') }]}
                >
                  <Input autoComplete="off" inputMode="numeric" />
                </Form.Item>
                <Button
                  type="text"
                  style={{ height: 44, padding: 0 }}
                  onClick={refresh}
                >
                  {captcha.url ? (
                    <img
                      height={40}
                      alt={msg('chat.refresh')}
                      src={captcha.url}
                    />
                  ) : (
                    msg('chat.refresh')
                  )}
                </Button>
              </div>
            </Form.Item>
          </>
        )}
      </Form>
    </Modal>
  );
}
