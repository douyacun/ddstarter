import { useIntl } from '@umijs/max';
import { msg, type MessageKey } from '@/i18n';
import {
  Alert,
  Button,
  Col,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  message,
  Row,
  Space,
  Spin,
  Switch,
  Typography,
} from 'antd';
import { menuLabels } from '../../Menu/filter';
import { useEffect, useMemo, useState } from 'react';
import { fetchMenu } from '@/services/system/menu';
import { addRole, getRole, updateRole } from '@/services/system/role';
import {
  changes,
  flatten,
  grantTree,
  isBuiltinAdmin,
  roleIds,
} from '../permissions';
import MenuTree from './MenuTree';

type RoleModalProps = {
  onSuccess: () => void;
  onCancel: () => void;
  visible: boolean;
  title: string;
  id?: number;
  copy?: boolean;
};

/** 分别处理新增、复制和编辑，更新时提交原始版本以检测并发冲突。 */
export default function RoleModal({
  id,
  copy,
  title,
  visible,
  onCancel,
  onSuccess,
}: RoleModalProps) {
  const intl = useIntl();
  const [form] = Form.useForm<API.Role>();
  const [modal, holder] = Modal.useModal();
  const [source, setSource] = useState<API.Role>();
  const [menus, setMenus] = useState<API.Menu[]>([]);
  const roots = useMemo(() => grantTree(menuLabels(menus, intl.messages)), [menus, intl]);
  const [selected, setSelected] = useState(new Set<string>());
  const [error, setError] = useState<MessageKey | ''>('');
  const [retry, setRetry] = useState(0);
  const [dirty, setDirty] = useState(false);
  const [preview, setPreview] = useState<API.Role>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<MessageKey | ''>('');
  const edit = Boolean(id) && !copy;
  const admin = edit && isBuiltinAdmin(source);
  const [conflict, setConflict] = useState(false);
  const nodes = flatten(roots);
  const initial = roleIds(edit ? source : undefined);
  const { added, removed } = changes(nodes, initial, selected);
  const legacy = [...roleIds(source)].filter(
    (key) => !nodes.some((n) => n.id === key),
  ).length;
  useEffect(() => {
    let active = true;
    setError('');
    async function load() {
      const [response, detail] = await Promise.all([
        fetchMenu({ for_role: 1 }),
        id ? getRole(id) : undefined,
      ]);
      if (!active) return;
      if (
        response.success === false ||
        !response.data ||
        (id && (!detail?.data || detail.success === false))
      )
        throw Error();
      const role = detail?.data;
      if (copy && isBuiltinAdmin(role)) {
        setError('permissions.builtin');
        return;
      }
      if (
        (id && !role?.version) ||
        response.data.some((menu) => menu.has_write === undefined)
      ) {
        setError('permissions.stale');
        return;
      }
      const tree = grantTree(response.data);
      if (!tree.length) {
        setError('permissions.none');
        return;
      }
      const ids = roleIds(role);
      setMenus(response.data);
      setSource(role);
      setSelected(
        copy
          ? new Set(
              flatten(tree)
                .filter((n) => ids.has(n.id))
                .map((n) => n.id),
            )
          : ids,
      );
      form.setFieldsValue({
        name: copy ? undefined : role?.name,
        code: copy ? undefined : role?.code,
        description: role?.description,
        sequence: role?.sequence ?? 0,
        statusChecked: role ? role.status === 1 : true,
      });
    }
    load().catch(() => {
      if (active) setError('permissions.loadError');
    });
    return () => {
      active = false;
    };
  }, [id, copy, retry, form]);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = true;
    };
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [dirty]);

  const close = () => {
    if (saving) return;
    if (!dirty) {
      onCancel();
      return;
    }
    modal.confirm({
      title: msg('permissions.discardPrompt'),
      okText: msg('permissions.discard'),
      cancelText: msg('permissions.continue'),
      onOk: onCancel,
    });
  };
  const review = (values: API.Role) => {
    if (
      !nodes.some((n) => n.kind !== 'module' && selected.has(n.id)) &&
      (!edit || added.length || removed.length || !initial.size)
    ) {
      message.warning(msg('permissions.pageRequired'));
      return;
    }
    const { statusChecked, ...fields } = values;
    setFailure('');
    setPreview({
      ...fields,
      version: edit ? source?.version : undefined,
      status: statusChecked ? 1 : 0,
      menus: [...selected].map((menu_id) => ({ menu_id })),
    });
  };
  const save = async () => {
    if (!preview || saving || conflict) return;
    setSaving(true);
    setFailure('');
    try {
      const res =
        edit && id ? await updateRole(id, preview) : await addRole(preview);
      if (!res.success) throw Error();
      message.success(msg('permissions.saved'));
      onSuccess();
    } catch (error) {
      const reason = (error as { response?: { data?: { errorName?: string } } })
        ?.response?.data?.errorName;
      if (reason === 'ROLE_CODE_EXISTS') {
        setFailure('permissions.duplicate');
        return;
      }
      if (reason === 'ROLE_VERSION_CONFLICT') {
        setConflict(true);
        return;
      }
      setFailure('permissions.unknown');
    } finally {
      setSaving(false);
    }
  };
  const ready = (!id || !!source) && roots.length > 0;
  return (
    <Drawer
      open={visible}
      title={title}
      className="system-editor"
      width="min(960px, 100vw)"
      onClose={close}
      footer={
        <Space style={{ display: 'flex', justifyContent: 'end' }}>
          <Button onClick={close}>{msg('common.cancel')}</Button>
          <Button
            type="primary"
            disabled={!ready || !!error}
            onClick={() => form.submit()}
          >
            {msg('permissions.preview')}
          </Button>
        </Space>
      }
    >
      {holder}
      {error ? (
        <Alert
          type="error"
          showIcon
          message={msg(error)}
          action={
            <Button onClick={() => setRetry((v) => v + 1)}>{msg('permissions.reload')}</Button>
          }
        />
      ) : (
        <Spin spinning={!ready}>
          <Form
            form={form}
            disabled={!ready}
            layout="vertical"
            onFinish={review}
            onValuesChange={() => setDirty(true)}
            autoComplete="off"
          >
            {copy && source && (
              <Typography.Paragraph type="secondary">
                {msg('permissions.copyHint', { name: source.name || '' })}
              </Typography.Paragraph>
            )}
            <Row gutter={16}>
              <Col xs={24} sm={9}>
                <Form.Item
                  name="name"
                  label={msg('permissions.name')}
                  rules={[
                    {
                      required: true,
                      whitespace: true,
                      message: msg('permissions.nameHint'),
                    },
                  ]}
                >
                  <Input placeholder={msg('permissions.nameHint')} />
                </Form.Item>
              </Col>
              <Col xs={24} sm={9}>
                <Form.Item
                  name="code"
                  label={msg('permissions.code')}
                  rules={[
                    {
                      required: true,
                      whitespace: true,
                      message: msg('permissions.codeHint'),
                    },
                  ]}
                >
                  <Input
                    spellCheck={false}
                    disabled={admin}
                    placeholder={msg('permissions.unique')}
                  />
                </Form.Item>
              </Col>
              <Col xs={24} sm={6}>
                <Form.Item
                  name="statusChecked"
                  label={msg('common.status')}
                  valuePropName="checked"
                >
                  <Switch checkedChildren={msg('common.enable')} unCheckedChildren={msg('common.disable')} />
                </Form.Item>
              </Col>
              <Col xs={24} sm={18}>
                <Form.Item name="description" label={msg('permissions.description')}>
                  <Input.TextArea
                    autoSize={{ minRows: 1, maxRows: 3 }}
                    placeholder={msg('permissions.optional')}
                  />
                </Form.Item>
              </Col>
              <Col xs={24} sm={6}>
                <Form.Item
                  name="sequence"
                  label={msg('permissions.sort')}
                  getValueFromEvent={(v) => v ?? 0}
                >
                  <InputNumber precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
          </Form>
          {!!legacy && (
            <Typography.Paragraph type="secondary">
              {copy ? msg('permissions.legacyCopy', { count: legacy }) : msg('permissions.legacySave', { count: legacy })}
            </Typography.Paragraph>
          )}
          {ready && (
            <MenuTree
              roots={roots}
              selected={selected}
              onChange={(next) => {
                setSelected(next);
                setDirty(true);
              }}
            />
          )}
        </Spin>
      )}
      <Modal
        open={!!preview}
        title={msg('permissions.review')}
        okText={conflict ? msg('permissions.discardReload') : msg('permissions.confirm')}
        cancelText={msg('permissions.back')}
        confirmLoading={saving}
        okButtonProps={{ disabled: !!failure }}
        closable={!saving}
        maskClosable={false}
        onCancel={() => {
          if (!saving) setPreview(undefined);
        }}
        onOk={() => {
          if (!conflict) return void save();
          setPreview(undefined);
          setConflict(false);
          setDirty(false);
          setMenus([]);
          setSource(undefined);
          form.resetFields();
          setRetry((v) => v + 1);
        }}
      >
        <Typography.Paragraph strong>
          {preview?.name}（{preview?.code}） ·{' '}
          {preview?.status ? msg('common.enable') : msg('common.disable')}
        </Typography.Paragraph>
        {edit && (
          <Typography.Paragraph>
            {msg('permissions.accounts', { count: source?.account_count ?? msg('permissions.unknownCount') })}
          </Typography.Paragraph>
        )}
        {edit && source?.status !== preview?.status && (
          <Alert
            type="warning"
            message={
              preview?.status
                ? msg('permissions.enable')
                : msg('permissions.disable')
            }
          />
        )}
        <div
          style={{
            maxHeight: '45vh',
            overflowY: 'auto',
            overflowWrap: 'anywhere',
          }}
        >
          {!conflict && !added.length && !removed.length && <p>{msg('permissions.unchanged')}</p>}
          {[
            { label: msg('common.added'), items: added },
            { label: msg('common.removed'), items: removed },
          ].map(
            ({ label, items }) =>
              items.length > 0 && (
                <div key={label}>
                  <Typography.Text strong>
                    {msg('permissions.changeCount', { label, count: items.length })}
                  </Typography.Text>
                  <ul>
                    {items.map((item) => (
                      <li key={item.id}>
                        {item.label}（
                        {item.kind === 'module'
                          ? msg('permissions.folder')
                          : item.kind === 'page'
                            ? item.hasWrite
                              ? msg('permissions.writable')
                              : msg('permissions.page')
                            : msg('common.action')}
                        ）
                      </li>
                    ))}
                  </ul>
                </div>
              ),
          )}
        </div>
        {conflict && (
          <Alert
            type="warning"
            showIcon
            message={msg('permissions.conflict')}
          />
        )}
        {failure && <Alert type="error" message={msg(failure)} />}
      </Modal>
    </Drawer>
  );
}
