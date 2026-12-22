import { MobileActions, useMobileTable, mobilePagination } from '../MobileTable';
import React, {useRef, useReducer} from 'react';
import {useIntl} from '@umijs/max';
import type {ProColumns, ActionType} from '@ant-design/pro-components';
import {PageContainer, type PageContainerProps, ProTable} from '@ant-design/pro-components';
import { Grid, Space, Tag, message} from 'antd';
import {fetchUser, delUser} from '@/services/system/user';
import UserModal from './components/SaveForm';
import {AddButton, EditIconButton, DelIconButton} from '@/components/Button';

enum ActionTypeEnum {
  ADD,
  EDIT,
  CANCEL,
}

interface Action {
  type: ActionTypeEnum;
  payload?: API.User;
}

interface State {
  visible: boolean;
  id?: number;
}

/** 展示账号分页列表与角色，提交成功后刷新列表。 */
const User: React.FC<{ page: PageContainerProps }> = ({ page }) => {
  const intl = useIntl();
  const actionRef = useRef<ActionType>(null);
  const addTitle = intl.formatMessage({id: 'pages.system.user.add'});
  const editTitle = intl.formatMessage({id: 'pages.system.user.edit'});
  const delTip = intl.formatMessage({id: 'pages.system.user.delTip'});

  const [state, dispatch] = useReducer(
    (pre: State, action: Action) => {
      switch (action.type) {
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
    {visible: false},
  );

  const compact = Grid.useBreakpoint().md === false;
  const mobile = useMobileTable<API.User>('user', (row) => ({
    username: row.username, name: row.name,
    roles: row.roles?.map((role) => role.role_name).join('、'),
  }));
  const remove = async (record: API.User) => {
    const res = await delUser(record.id!);
    if (res.success) {
      message.success(intl.formatMessage({ id: 'component.message.success.delete' }));
      actionRef.current?.reload();
    }
  };
  const columns: ProColumns<API.User>[] = [
    {
      title: intl.formatMessage({id: 'pages.system.user.form.username'}),
      dataIndex: 'username',
      ellipsis: compact,
      width: compact ? undefined : 160,
      key: 'username', // Query field name
    },
    {
      title: intl.formatMessage({id: 'pages.system.user.form.name'}),
      dataIndex: 'name',
      hideInTable: compact,
      ellipsis: true,
      width: 160,
      key: 'name', // Query field name
    },
    {
      title: intl.formatMessage({id: 'pages.system.user.form.roles'}),
      dataIndex: 'roles',
      hideInTable: compact,
      width: 200,
      search: false,
      render: (_, record) => {
        return record.roles ? (
          <Space>
            {record.roles?.map((role) => (
              <Tag color="blue" key={role.role_id}>
                {role.role_name}
              </Tag>
            ))}
          </Space>
        ) : (
          '-'
        );
      },
    },
    {
      title: intl.formatMessage({id: 'pages.system.user.form.status'}),
      dataIndex: 'status',
      width: compact ? (intl.locale === 'en-US' ? 88 : 76) : 130,
      key: 'status', // Query field name
      valueType: 'select',
      valueEnum: {
        [1]: {
          text: intl.formatMessage({id: 'pages.system.user.form.status.activated'}),
          status: 'Success',
        },
        [0]: {
          text: intl.formatMessage({id: 'pages.system.user.form.status.freezed'}),
          status: 'Error',
        },
      },
      render: (_, record) => {
        if (compact) return mobile.status(record);
        const status = record.status;
        return (
          <Tag color={status === 1 ? 'success' : 'error'}>
            {status === 1
              ? intl.formatMessage({id: 'pages.system.user.form.status.activated'})
              : intl.formatMessage({id: 'pages.system.user.form.status.freezed'})}
          </Tag>
        );
      },
    },
    {
      title: intl.formatMessage({id: 'pages.system.user.form.created_at'}),
      dataIndex: 'created_at',
      hideInTable: compact,
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({id: 'pages.system.user.form.updated_at'}),
      dataIndex: 'updated_at',
      hideInTable: compact,
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({id: 'pages.table.column.operation'}),
      valueType: 'option',
      key: 'option',
      width: compact ? (intl.locale === 'en-US' ? 68 : 56) : 130,
      fixed: compact ? undefined : 'right', // 固定在右侧
      render: (_, record) => compact ? (
        <MobileActions
          view={() => mobile.show(record)}
          edit={() => dispatch({ type: ActionTypeEnum.EDIT, payload: record })}
          remove={() => remove(record)}
          delTip={delTip}
        />
      ) : (
        <Space size={2}>
          <EditIconButton
            key="edit"
            code="edit"
            onClick={() => {
              dispatch({type: ActionTypeEnum.EDIT, payload: record});
            }}
          />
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
    <PageContainer
      {...page}
      extra={compact && !page.tabList ? add : undefined}
      tabBarExtraContent={compact && page.tabList ? add : undefined}
    >
      {compact && mobile.content}
      <ProTable<API.User, API.PaginationParam>
        columns={columns}
        actionRef={actionRef}
        request={fetchUser}
        rowKey="id"
        cardBordered
        search={compact ? false : { labelWidth: 'auto' }}
        params={compact ? mobile.params : undefined}
        onRow={compact ? mobile.onRow : undefined}
        scroll={compact ? undefined : { x: 'max-content' }}
        pagination={compact ? { pageSize: 10, ...mobilePagination } : { pageSize: 10, showSizeChanger: true }}
        options={compact ? false : {
          density: true,
          fullScreen: true,
          reload: true,
        }}
        dateFormatter="string"
        toolBarRender={compact ? false : () => [add]}
      />

      <UserModal
        visible={state.visible}
        title={state.id ? editTitle : addTitle}
        id={state.id}
        onCancel={() => {
          dispatch({type: ActionTypeEnum.CANCEL});
        }}
        onSuccess={() => {
          dispatch({type: ActionTypeEnum.CANCEL});
          actionRef.current?.reload();
        }}
      />
    </PageContainer>
  );
};

export default User;
