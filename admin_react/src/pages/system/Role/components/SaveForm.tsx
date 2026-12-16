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
import { useEffect, useState } from 'react';
import { fetchMenu } from '@/services/system/menu';
import { addRole, getRole, updateRole } from '@/services/system/role';
import { showPolicyResult } from '../../policyFeedback';
import {
  changes,
  flatten,
  type Grant,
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
  const [form] = Form.useForm<API.Role>();
  const [modal, holder] = Modal.useModal();
  const [source, setSource] = useState<API.Role>();
  const [roots, setRoots] = useState<Grant[]>([]);
  const [selected, setSelected] = useState(new Set<string>());
  const [error, setError] = useState('');
  const [retry, setRetry] = useState(0);
  const [dirty, setDirty] = useState(false);
  const [preview, setPreview] = useState<API.Role>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState('');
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
        setError('内置管理员不支持复制，请新建普通角色');
        return;
      }
      if (
        (id && !role?.version) ||
        response.data.some((menu) => menu.has_write === undefined)
      ) {
        setError('未获取最新授权信息，请重新加载');
        return;
      }
      const tree = grantTree(response.data);
      if (!tree.length) {
        setError('暂无可分配的权限，请检查菜单配置');
        return;
      }
      const ids = roleIds(role);
      setRoots(tree);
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
      if (active) setError('权限或角色加载失败');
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
      title: '放弃未保存的修改？',
      okText: '放弃修改',
      cancelText: '继续编辑',
      onOk: onCancel,
    });
  };
  const review = (values: API.Role) => {
    if (
      !nodes.some((n) => n.kind !== 'module' && selected.has(n.id)) &&
      (!edit || added.length || removed.length || !initial.size)
    ) {
      message.warning('请至少选择一个页面');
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
      showPolicyResult(res.data, '角色已保存');
      onSuccess();
    } catch (error) {
      const reason = (error as { response?: { data?: { errorName?: string } } })
        ?.response?.data?.errorName;
      if (reason === 'ROLE_CODE_EXISTS') {
        setFailure('角色编码已存在，请核对角色列表或返回编辑更换编码。');
        return;
      }
      if (reason === 'ROLE_VERSION_CONFLICT') {
        setConflict(true);
        return;
      }
      setFailure('未能确认保存结果，请核对角色列表后再试。');
    } finally {
      setSaving(false);
    }
  };
  const ready = (!id || !!source) && roots.length > 0;
  return (
    <Drawer
      open={visible}
      title={title}
      width="min(960px, 100vw)"
      onClose={close}
      footer={
        <Space style={{ display: 'flex', justifyContent: 'end' }}>
          <Button onClick={close}>取消</Button>
          <Button
            type="primary"
            disabled={!ready || !!error}
            onClick={() => form.submit()}
          >
            预览并保存
          </Button>
        </Space>
      }
    >
      {holder}
      {error ? (
        <Alert
          type="error"
          showIcon
          message={error}
          action={
            <Button onClick={() => setRetry((v) => v + 1)}>重新加载</Button>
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
                从「{source.name}
                」复制可分配的权限，请填写新名称和编码。账号绑定不会复制。
              </Typography.Paragraph>
            )}
            <Row gutter={16}>
              <Col xs={12} sm={9}>
                <Form.Item
                  name="name"
                  label="角色名称"
                  rules={[
                    {
                      required: true,
                      whitespace: true,
                      message: '请输入角色名称',
                    },
                  ]}
                >
                  <Input placeholder="请输入角色名称" />
                </Form.Item>
              </Col>
              <Col xs={12} sm={9}>
                <Form.Item
                  name="code"
                  label="角色编码"
                  rules={[
                    {
                      required: true,
                      whitespace: true,
                      message: '请输入角色编码',
                    },
                  ]}
                >
                  <Input
                    spellCheck={false}
                    disabled={admin}
                    placeholder="请输入唯一编码"
                  />
                </Form.Item>
              </Col>
              <Col xs={6} sm={6}>
                <Form.Item
                  name="statusChecked"
                  label="状态"
                  valuePropName="checked"
                >
                  <Switch checkedChildren="启用" unCheckedChildren="禁用" />
                </Form.Item>
              </Col>
              <Col xs={11} sm={18}>
                <Form.Item name="description" label="描述">
                  <Input.TextArea
                    autoSize={{ minRows: 1, maxRows: 3 }}
                    placeholder="选填"
                  />
                </Form.Item>
              </Col>
              <Col xs={7} sm={6}>
                <Form.Item
                  name="sequence"
                  label="排序值"
                  getValueFromEvent={(v) => v ?? 0}
                >
                  <InputNumber precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
          </Form>
          {!!legacy && (
            <Typography.Paragraph type="secondary">
              有 {legacy} 项停用或不可分配的历史授权，
              {copy ? '本次不复制' : '保存时保留原绑定'}。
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
        title="确认角色变更"
        okText={conflict ? '放弃修改并重新加载' : '确认保存'}
        cancelText="返回编辑"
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
          setRoots([]);
          setSource(undefined);
          form.resetFields();
          setRetry((v) => v + 1);
        }}
      >
        <Typography.Paragraph strong>
          {preview?.name}（{preview?.code}） ·{' '}
          {preview?.status ? '启用' : '禁用'}
        </Typography.Paragraph>
        {edit && (
          <Typography.Paragraph>
            关联账号 {source?.account_count ?? '数量未知'}
            {source?.account_count != null ? ' 个' : ''}
            （含停用账号）。账号最终权限由全部启用角色共同决定。
          </Typography.Paragraph>
        )}
        {edit && source?.status !== preview?.status && (
          <Alert
            type="warning"
            message={
              preview?.status
                ? '启用后，关联账号将获得本角色权限。'
                : '停用后，本角色将不再提供权限。'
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
          {!conflict && !added.length && !removed.length && <p>授权项无变化</p>}
          {[
            { label: '新增', items: added },
            { label: '移除', items: removed },
          ].map(
            ({ label, items }) =>
              items.length > 0 && (
                <div key={label}>
                  <Typography.Text strong>
                    {label} {items.length} 项
                  </Typography.Text>
                  <ul>
                    {items.map((item) => (
                      <li key={item.id}>
                        {item.label}（
                        {item.kind === 'module'
                          ? '目录'
                          : item.kind === 'page'
                            ? item.hasWrite
                              ? '页面，含写入'
                              : '页面'
                            : '操作'}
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
            message="角色已被修改或删除，本次未保存。请重新加载后核对最新权限。"
          />
        )}
        {failure && <Alert type="error" message={failure} />}
      </Modal>
    </Drawer>
  );
}
