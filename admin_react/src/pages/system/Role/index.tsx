import { canOperate } from '@/services/system/permissions';
import { CopyOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import { Button, Space, Tag, Tooltip } from 'antd';
import React, { useReducer, useRef } from 'react';
import { useIntl, useMatch, useModel } from '@umijs/max';
import { AddButton, DelIconButton, EditIconButton } from '@/components/Button';
import { delRole, fetchRole } from '@/services/system/role';
import { showPolicyResult } from '../policyFeedback';
import RoleModal from './components/SaveForm';
import { isBuiltinAdmin } from './permissions';

enum ActionTypeEnum {
  COPY,
  ADD,
  EDIT,
  CANCEL,
}

interface Action {
  type: ActionTypeEnum;
  payload?: API.Role;
}

interface State {
  visible: boolean;
  title: string;
  id?: number;
  copy?: boolean;
}

/** 按条件分页查询角色，复制操作需同时具备读取和新增权限。 */
const Role: React.FC = () => {
  const intl = useIntl();
  const { initialState } = useModel('@@initialState');
  const match = useMatch(window.location.pathname);
  const routeCode = initialState?.routePathCodeMap?.[match?.pathname ?? ''];
  const canAdd = canOperate(initialState?.currentUser?.permissions, routeCode, 'copy');
  const actionRef = useRef<ActionType>(null);
  const addTitle = intl.formatMessage({ id: 'pages.system.role.add' });
  const editTitle = intl.formatMessage({ id: 'pages.system.role.edit' });
  const delTip = intl.formatMessage({ id: 'pages.system.role.delTip' });

  const [state, dispatch] = useReducer(
    (pre: State, action: Action) => {
      switch (action.type) {
        case ActionTypeEnum.COPY:
          return {
            visible: true,
            title: '复制角色',
            id: action.payload?.id,
            copy: true,
          };
        case ActionTypeEnum.ADD:
          return {
            visible: true,
            title: addTitle,
          };
        case ActionTypeEnum.EDIT:
          return {
            visible: true,
            title: editTitle,
            id: action.payload?.id,
          };
        case ActionTypeEnum.CANCEL:
          return {
            visible: false,
            title: '',
            id: undefined,
          };
        default:
          return pre;
      }
    },
    { visible: false, title: '' },
  );

  const columns: ProColumns<API.Role>[] = [
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.name' }),
      dataIndex: 'name',
      ellipsis: true,
      width: 160,
      key: 'name', // Query field name
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.code' }),
      dataIndex: 'code',
      width: 160,
      key: 'code', // Query field name
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.sequence' }),
      dataIndex: 'sequence',
      width: 120,
      search: false,
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.status' }),
      dataIndex: 'status',
      width: 130,
      search: false,
      render: (_, record) => {
        const status = record.status;
        return (
          <Tag color={status === 1 ? 'success' : 'error'}>
            {status === 1
              ? intl.formatMessage({
                  id: 'pages.system.role.form.status.enabled',
                })
              : intl.formatMessage({
                  id: 'pages.system.role.form.status.disabled',
                })}
          </Tag>
        );
      },
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.created_at' }),
      dataIndex: 'created_at',
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.updated_at' }),
      dataIndex: 'updated_at',
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({ id: 'pages.table.column.operation' }),
      valueType: 'option',
      key: 'option',
      fixed: 'right', // 固定在右侧
      width: 130,
      render: (_, record) => (
        <Space size={2}>
          <EditIconButton
            key="edit"
            code="edit"
            onClick={() => {
              dispatch({ type: ActionTypeEnum.EDIT, payload: record });
            }}
          />
          {canAdd && !isBuiltinAdmin(record) && (
            <Tooltip title="复制角色">
              <Button
                type="text"
                aria-label="复制角色"
                icon={<CopyOutlined />}
                onClick={() =>
                  dispatch({ type: ActionTypeEnum.COPY, payload: record })
                }
              />
            </Tooltip>
          )}
          <DelIconButton
            key="delete"
            code="delete"
            title={delTip}
            onConfirm={async () => {
              const res = await delRole(record.id!);
              if (res.success) {
                showPolicyResult(
                  res.data,
                  intl.formatMessage({
                    id: 'component.message.success.delete',
                  }),
                );
                actionRef.current?.reload();
              }
            }}
          />
        </Space>
      ),
    },
  ];

  return (
    <PageContainer>
      <ProTable<API.Role, API.PaginationParam>
        columns={columns}
        actionRef={actionRef}
        request={fetchRole}
        rowKey="id"
        cardBordered
        search={{
          labelWidth: 'auto',
        }}
        pagination={{ pageSize: 10, showSizeChanger: true }}
        options={{
          density: true,
          fullScreen: true,
          reload: true,
        }}
        scroll={{ x: 'max-content' }}
        dateFormatter="string"
        toolBarRender={() => [
          <AddButton
            key="add"
            code="add"
            onClick={() => {
              dispatch({ type: ActionTypeEnum.ADD });
            }}
          />,
        ]}
      />

      {state.visible && (
        <RoleModal
          copy={state.copy}
          visible={state.visible}
          title={state.title}
          id={state.id}
          onCancel={() => {
            dispatch({ type: ActionTypeEnum.CANCEL });
          }}
          onSuccess={() => {
            dispatch({ type: ActionTypeEnum.CANCEL });
            actionRef.current?.reload();
          }}
        />
      )}
    </PageContainer>
  );
};

export default Role;
