import { canOperate } from '@/services/system/permissions';
import React from 'react';
import {
  PlusOutlined,
  PlusCircleOutlined,
  DeleteOutlined,
  EditOutlined,
  QuestionCircleOutlined,
  UploadOutlined,
  ImportOutlined,
} from '@ant-design/icons';
import {Button, Tooltip, Popconfirm} from 'antd';
import type {ButtonProps, PopconfirmProps} from 'antd';
import {useMatch, useModel, useIntl} from '@umijs/max';
import {ProFormInstance} from "@ant-design/pro-components";
import {Auth} from "@/utils";
import {curry} from "lodash";

export type AddButtonProps = ButtonProps & { code: string };

/** 当前页面具备新增权限时展示主按钮，操作码由调用方传入。 */
const AddButton: React.FC<AddButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap?.[match?.pathname ?? ""];
  const show = canOperate(initialState?.currentUser?.permissions, code, props.code);

  return (
    <>
      {show && (
        <Button icon={<PlusOutlined/>} type="primary" {...props} title={undefined}>
          {props.title ? props.title : intl.formatMessage({id: 'button.add'})}
        </Button>
      )}
    </>
  );
};
export type AddIconButtonProps = ButtonProps & { code: string };

/** 在可新增的父节点旁展示图标入口。 */
const AddIconButton: React.FC<AddIconButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();
  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap?.[match?.pathname ?? ""];
  const show = canOperate(initialState?.currentUser?.permissions, code, props.code);

  return (
    <>
      {show && (
        <Tooltip
          title={
            props.title
              ? props.title
              : intl.formatMessage({id: 'button.add', defaultMessage: '添加'})
          }
        >
          <Button
            size="middle"
            shape="circle"
            type="link"
            icon={<PlusCircleOutlined/>}
            style={{border: 0}}
            {...props}
            title={undefined}
          />
        </Tooltip>
      )}
    </>
  );
};

export type DelIconButtonProps = {
  buttonProps?: ButtonProps;
} & PopconfirmProps & { code: string };

/** 按删除权限展示确认控件，用户确认后才触发回调。 */
const DelIconButton: React.FC<DelIconButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap?.[match?.pathname ?? ""];
  const show = canOperate(initialState?.currentUser?.permissions, code, props.code);

  return (
    <>
      {show && (
        <Popconfirm
          {...props}
          key="delete"
          title={props.title}
          icon={<QuestionCircleOutlined style={{color: 'red'}}/>}
          placement="topLeft"
          onCancel={(e) => e!.stopPropagation()}
        >
          <Tooltip
            title={
              props.buttonProps?.title
                ? props.buttonProps.title
                : intl.formatMessage({id: 'button.delete', defaultMessage: '删除'})
            }
          >
            <Button
              size="middle"
              shape="circle"
              danger
              icon={<DeleteOutlined/>}
              style={{border: 0}}
              onClick={(e) => e.stopPropagation()}
              {...props.buttonProps}
              title={undefined}
            />
          </Tooltip>
        </Popconfirm>
      )}
    </>
  );
};

export type EditIconButtonProps = {
  icon?: React.ReactNode;
} & ButtonProps & { code: string };

/** 同时拥有详情和修改权限时开放编辑入口。 */
const EditIconButton: React.FC<EditIconButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap?.[match?.pathname ?? ""];
  const show = canOperate(initialState?.currentUser?.permissions, code, props.code);

  return (
    <>
      {show && (
        <Tooltip
          title={
            props.title
              ? props.title
              : intl.formatMessage({id: 'button.edit', defaultMessage: '编辑'})
          }
        >
          <Button
            size="middle"
            shape="circle"
            type="link"
            icon={props.icon ? props.icon : <EditOutlined/>}
            style={{border: 0}}
            {...props}
            title={undefined}
          />
        </Tooltip>
      )}
    </>
  );
};
export type ExportButtonProps = ButtonProps & {
  code: string,
  url: string,
  formRef: React.RefObject<ProFormInstance | undefined>
};

/** 按当前筛选条件打开旧版导出地址，仅用于兼容接口。 */
const ExportButton: React.FC<ExportButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();
  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap?.[match?.pathname ?? ""];
  const show = Object.hasOwn(initialState?.flatMenus ?? {}, `${code}.${props.code}`);

  const onClick = () => {
    // 1. 获取原始参数
    let params: Record<string, any> = {
      "token": Auth.getToken()
    };
    const query = props.formRef?.current?.getFieldsValue() ?? {}
    Object.keys(query).forEach((key) => {
      if (query[key] !== undefined) {
        params[key] = query[key];
      }
    });
    const searchParams = new URLSearchParams(params);
    window.open(props.url + "?" + searchParams, "_blank");
  }

  return (
    <>
      {show && (
        <Button icon={<UploadOutlined/>} type="primary" {...props} title={undefined} onClick={onClick}>
          {props.title
            ? props.title
            : intl.formatMessage({id: 'button.export', defaultMessage: '导出'})}
        </Button>
      )}
    </>
  );
};
export type ImportButtonProps = ButtonProps & { code: string };

/** 按菜单操作码控制导入入口，文件校验由调用方负责。 */
const ImportButton: React.FC<ImportButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap?.[match?.pathname ?? ""];
  const show = Object.hasOwn(initialState?.flatMenus ?? {}, `${code}.${props.code}`);

  return (
    <>
      {show && (
        <Button icon={<ImportOutlined/>} type="primary" {...props} title={undefined}>
          {props.title
            ? props.title
            : intl.formatMessage({id: 'button.import', defaultMessage: '导入'})}
        </Button>
      )}
    </>
  );
};


export {AddButton, AddIconButton, DelIconButton, EditIconButton, ExportButton, ImportButton};
