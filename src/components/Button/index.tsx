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
import {useMatch, useModel, useIntl} from 'umi';
import {ProFormInstance} from "@ant-design/pro-components";
import {Auth} from "@/utils";
import {curry} from "lodash";

export type AddButtonProps = ButtonProps & { code: string };

const AddButton: React.FC<AddButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap![match?.pathname!];
  const show = initialState!.flatMenus!.hasOwnProperty(`${code}.${props.code}`);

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

const AddIconButton: React.FC<AddIconButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();
  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap![match?.pathname!];
  const show = initialState!.flatMenus!.hasOwnProperty(`${code}.${props.code}`);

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

const DelIconButton: React.FC<DelIconButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap![match?.pathname!];
  const show = initialState!.flatMenus!.hasOwnProperty(`${code}.${props.code}`);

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

const EditIconButton: React.FC<EditIconButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap![match?.pathname!];
  const show = initialState!.flatMenus!.hasOwnProperty(`${code}.${props.code}`);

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

const ExportButton: React.FC<ExportButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();
  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap![match?.pathname!];
  const show = initialState!.flatMenus!.hasOwnProperty(`${code}.${props.code}`);

  const onClick = () => {
    // 1. 获取原始参数
    let params: Record<string, any> = {
      "token": Auth.getToken()
    };
    const query = props.formRef?.current?.getFieldsValue()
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

const ImportButton: React.FC<ImportButtonProps> = (props) => {
  const {initialState} = useModel('@@initialState');
  const intl = useIntl();

  const match = useMatch(window.location.pathname);
  const code = initialState?.routePathCodeMap![match?.pathname!];
  const show = initialState!.flatMenus!.hasOwnProperty(`${code}.${props.code}`);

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
