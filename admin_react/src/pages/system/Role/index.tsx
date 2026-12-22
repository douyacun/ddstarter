import { msg } from '@/i18n';
import { MobileActions, useMobileTable, mobilePagination } from '../MobileTable';
import { canOperate } from '@/services/system/permissions';
import { CopyOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import { Grid, Button, message, Space, Tag, Tooltip } from 'antd';
import React, { useReducer, useRef } from 'react';
import { useIntl, useMatch, useModel } from '@umijs/max';
import { AddButton, DelIconButton, EditIconButton } from '@/components/Button';
import { delRole, fetchRole } from '@/services/system/role';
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
            id: action.payload?.id,
            copy: true,
          };
        case ActionTypeEnum.ADD:
          return {
            visible: true,
          };
        case ActionTypeEnum.EDIT:
          return {
            visible: true,
            id: action.payload?.id,
          };
        case ActionTypeEnum.CANCEL:
          return {
            visible: false,
            id: undefined,
          };
        default:
          return pre;
      }
    },
    { visible: false },
  );

  const compact = Grid.useBreakpoint().md === false;
  const mobile = useMobileTable<API.Role>('role', (row) => ({
    name: row.name, code: row.code, sequence: row.sequence,
  }));
  const remove = async (record: API.Role) => {
    const res = await delRole(record.id!);
    if (res.success) {
      message.success(intl.formatMessage({ id: 'component.message.success.delete' }));
      actionRef.current?.reload();
    }
  };
  const columns: ProColumns<API.Role>[] = [
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.name' }),
      dataIndex: 'name',
      ellipsis: true,
      width: compact ? undefined : 160,
      key: 'name', // Query field name
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.code' }),
      dataIndex: 'code',
      hideInTable: compact,
      width: 160,
      key: 'code', // Query field name
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.sequence' }),
      dataIndex: 'sequence',
      hideInTable: compact,
      width: 120,
      search: false,
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.status' }),
      dataIndex: 'status',
      width: compact ? (intl.locale === 'en-US' ? 88 : 76) : 130,
      search: false,
      render: (_, record) => {
        if (compact) return mobile.status(record);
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
      hideInTable: compact,
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({ id: 'pages.system.role.form.updated_at' }),
      dataIndex: 'updated_at',
      hideInTable: compact,
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({ id: 'pages.table.column.operation' }),
      valueType: 'option',
      key: 'option',
      fixed: compact ? undefined : 'right', // 固定在右侧
      width: compact ? (intl.locale === 'en-US' ? 68 : 56) : 130,
      render: (_, record) => compact ? (
        <MobileActions
          view={() => mobile.show(record)}
          edit={() => dispatch({ type: ActionTypeEnum.EDIT, payload: record })}
          remove={() => remove(record)}
          delTip={delTip}
          extra={canAdd && !isBuiltinAdmin(record) ? {
            label: msg('permissions.copy'), onClick: () => dispatch({ type: ActionTypeEnum.COPY, payload: record }),
          } : undefined}
        />
      ) : (
        <Space size={2}>
          <EditIconButton
            key="edit"
            code="edit"
            onClick={() => {
              dispatch({ type: ActionTypeEnum.EDIT, payload: record });
            }}
          />
          {canAdd && !isBuiltinAdmin(record) && (
            <Tooltip title={msg('permissions.copy')}>
              <Button
                type="text"
                aria-label={msg('permissions.copy')}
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
            onConfirm={() => remove(record)}
          />
        </Space>
      ),
    },
  ];

  const add = (
    <AddButton key="add" code="add" onClick={() => dispatch({ type: ActionTypeEnum.ADD })} />
  );
  return (
    <PageContainer extra={compact ? add : undefined}>
      {compact && mobile.content}
      <ProTable<API.Role, API.PaginationParam>
        columns={columns}
        actionRef={actionRef}
        request={fetchRole}
        rowKey="id"
        cardBordered
        search={compact ? false : { labelWidth: 'auto' }}
        params={compact ? mobile.params : undefined}
        onRow={compact ? mobile.onRow : undefined}
        pagination={compact ? { pageSize: 10, ...mobilePagination } : { pageSize: 10, showSizeChanger: true }}
        options={compact ? false : {
          density: true,
          fullScreen: true,
          reload: true,
        }}
        scroll={compact ? undefined : { x: 'max-content' }}
        dateFormatter="string"
        toolBarRender={compact ? false : () => [add]}
      />

      {state.visible && (
        <RoleModal
          copy={state.copy}
          visible={state.visible}
          title={state.copy ? msg('permissions.copy') : state.id ? editTitle : addTitle}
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
