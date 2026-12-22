import { MobileActions, useMobileTable } from '../MobileTable';
import { PageContainer } from '@ant-design/pro-components';
import React, { useRef, useReducer } from 'react';
import type { ProColumns, ActionType } from '@ant-design/pro-components';
import { ProTable } from '@ant-design/pro-components';
import { Grid, message, Space, Tag } from 'antd';
import { useIntl } from '@umijs/max';
import { menuLabels, filterMenus, parentKeys } from './filter';
import { fetchMenu, delMenu } from '@/services/system/menu';
import MenuModal from './components/SaveForm';
import { AddButton, AddIconButton, EditIconButton, DelIconButton } from '@/components/Button';

enum ActionTypeEnum {
  ADD,
  ADD_CHILD,
  EDIT,
  CANCEL,
}

interface Action {
  type: ActionTypeEnum;
  payload?: API.Menu;
}

interface State {
  visible: boolean;
  id?: number;
  parentID?: number;
}

/** 展示菜单树，操作完成后重新读取服务端状态。 */
const Menu: React.FC = () => {
  const intl = useIntl();
  const actionRef = useRef<ActionType>(null);
  const addTitle = intl.formatMessage({ id: 'pages.system.menu.add' });
  const editTitle = intl.formatMessage({ id: 'pages.system.menu.edit' });
  const delTip = intl.formatMessage({ id: 'pages.system.menu.delTip' });

  const [state, dispatch] = useReducer(
    (pre: State, action: Action) => {
      switch (action.type) {
        case ActionTypeEnum.ADD:
          return {
            visible: true,
            parentID: undefined,
          };
        case ActionTypeEnum.ADD_CHILD:
          return {
            visible: true,
            parentID: action.payload?.id,
          };
        case ActionTypeEnum.EDIT:
          return {
            visible: true,
            id: action.payload?.id,
            parentID: action.payload?.parent_id,
          };
        case ActionTypeEnum.CANCEL:
          return {
            visible: false,
            id: undefined,
            parentID: undefined,
          };
        default:
          return pre;
      }
    },
    { visible: false },
  );

  const compact = Grid.useBreakpoint().md === false;
  const mobile = useMobileTable<API.Menu>('menu', (row) => ({
    name: row.name, code: row.code,
    type: intl.formatMessage({id: 'pages.system.menu.form.type.' + (row.type === 'page' ? 'page' : 'button') }),
  }));
  const [expanded, setExpanded] = React.useState<readonly React.Key[]>([]);
  const searching = compact && !!(mobile.params.name || mobile.params.code);
  const remove = async (record: API.Menu) => {
    const res = await delMenu(record.id!);
    if (res.success) {
      message.success(intl.formatMessage({ id: 'component.message.success.delete' }));
      actionRef.current?.reload();
    }
  };
  const columns: ProColumns<API.Menu>[] = [
    {
      title: intl.formatMessage({ id: 'pages.system.menu.form.name' }),
      dataIndex: 'name',
      ellipsis: true,
      width: compact ? undefined : 200,
      key: 'name', // Query field name
    },
    {
      title: intl.formatMessage({ id: 'pages.system.menu.form.code' }),
      dataIndex: 'code',
      hideInTable: compact,
      ellipsis: true,
      width: 160,
      key: 'code', // Query field name
    },
    // {
    //   title: intl.formatMessage({ id: 'pages.system.menu.form.sequence' }),
    //   dataIndex: 'sequence',
    //   width: 120,
    //   search: false,
    // },
    {
      title: intl.formatMessage({ id: 'pages.system.menu.form.type' }),
      dataIndex: 'type',
      hideInTable: compact,
      width: 120,
      search: false,
      render: (_, record) => {
        const status = record.type;
        return (
          <Tag style={{ border: 0 }}>
            {status === 'page'
              ? intl.formatMessage({ id: 'pages.system.menu.form.type.page' })
              : intl.formatMessage({ id: 'pages.system.menu.form.type.button' })}
          </Tag>
        );
      },
    },
    {
      title: intl.formatMessage({ id: 'pages.system.menu.form.status' }),
      dataIndex: 'status',
      width: compact ? (intl.locale === 'en-US' ? 88 : 76) : 130,
      search: false,
      render: (_, record) => {
        if (compact) return mobile.status(record);
        const status = record.status;
        return (
          <Tag color={status == 1 ? 'success' : 'error'}>
            {status === 1
              ? intl.formatMessage({ id: 'pages.system.menu.form.status.enabled' })
              : intl.formatMessage({ id: 'pages.system.menu.form.status.disabled' })}
          </Tag>
        );
      },
    },
    {
      title: intl.formatMessage({ id: 'pages.system.menu.form.created_at' }),
      dataIndex: 'created_at',
      hideInTable: compact,
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({ id: 'pages.system.menu.form.updated_at' }),
      dataIndex: 'updated_at',
      hideInTable: compact,
      valueType: 'dateTime',
      search: false,
      width: 180,
    },
    {
      title: intl.formatMessage({ id: 'pages.table.column.operation' }),
      valueType: 'option',
      fixed: compact ? undefined : 'right', // 固定在右侧
      key: 'option',
      width: compact ? (intl.locale === 'en-US' ? 68 : 56) : 130,
      render: (_, record) => compact ? (
        <MobileActions
          view={() => mobile.show(record)}
          edit={() => dispatch({ type: ActionTypeEnum.EDIT, payload: record })}
          remove={() => remove(record)}
          delTip={delTip}
          extra={record.type === 'page' ? {
            label: intl.formatMessage({ id: 'pages.system.menu.button.addChild' }),
            onClick: () => dispatch({ type: ActionTypeEnum.ADD_CHILD, payload: record }),
          } : undefined}
        />
      ) : (
        <Space>
          <EditIconButton
            key="edit"
            code="edit"
            onClick={() => {
              dispatch({ type: ActionTypeEnum.EDIT, payload: record });
            }}
          />
          {record.type === 'page' && (
            <AddIconButton
              key="add"
              code="add"
              title={intl.formatMessage({ id: 'pages.system.menu.button.addChild' })}
              onClick={() => {
                dispatch({ type: ActionTypeEnum.ADD_CHILD, payload: record });
              }}
            />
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
      <ProTable<API.Menu, API.PaginationParam>
        columns={columns}
        actionRef={actionRef}
        request={async (params) => {
          const response = await fetchMenu(params);
          const rows = menuLabels(response.data, intl.messages);
          return { ...response, data: filterMenus(rows, { name: params.name, code: params.code }) };
        }}
        onLoad={searching ? (rows) => setExpanded(parentKeys(rows)) : undefined}
        expandable={compact ? {
          indentSize: 10,
          ...(searching && { expandedRowKeys: expanded, onExpandedRowsChange: setExpanded }),
        } : undefined}
        rowKey="id"
        cardBordered
        search={compact ? false : { labelWidth: 'auto' }}
        params={{ ...(compact ? mobile.params : {}), locale: intl.locale }}
        onRow={compact ? mobile.onRow : undefined}
        scroll={compact ? undefined : { x: 'max-content' }}
        pagination={false}
        options={compact ? false : {
          density: true,
          fullScreen: true,
          reload: true,
        }}
        dateFormatter="string"
        toolBarRender={compact ? false : () => [add]}
      />

      <MenuModal
        visible={state.visible}
        id={state.id}
        parentID={state.parentID}
        title={state.id ? editTitle : addTitle}
        onCancel={() => {
          dispatch({ type: ActionTypeEnum.CANCEL });
        }}
        onSuccess={() => {
          dispatch({ type: ActionTypeEnum.CANCEL });
          actionRef.current?.reload();
        }}
      />
    </PageContainer>
  );
};

export default Menu;
