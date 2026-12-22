import { msg } from '@/i18n';
import type { ProFormInstance } from '@ant-design/pro-components';
import {
  ModalForm,
  ProFormItem,
  ProFormSwitch,
  ProFormText,
  ProFormTextArea,
} from '@ant-design/pro-components';
import { Col, message } from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import { useIntl } from '@umijs/max';
import { addUser, getUser, updateUser } from '@/services/system/user';
import { Util } from '@/utils';
import RoleSelect from './RoleSelect';

type UserModalProps = {
  onSuccess: () => void;
  onCancel: () => void;
  visible: boolean;
  title: string;
  id?: number;
};

/** 创建或修改账号，编辑时空密码表示保留原密码。 */
const UserModal: React.FC<UserModalProps> = (props: UserModalProps) => {
  const intl = useIntl();
  const formRef = useRef<ProFormInstance<API.User> | undefined>(undefined);
  const [userData, setUserData] = useState<API.User>();

  useEffect(() => {
    if (!props.visible) {
      return;
    }

    formRef.current?.resetFields();
    if (props.id) {
      getUser(props.id).then(async (res) => {
        if (res.data) {
          const data = res.data;
          setUserData(data);
          data.statusChecked = data.status === 1;
          formRef.current?.setFieldsValue(data);
        }
      });
    }
  }, [props]);

  return (
    <ModalForm<API.User>
      open={props.visible}
      title={props.title}
      width={800}
      formRef={formRef}
      layout="horizontal"
      grid={true}
      rowProps={{ gutter: 20 }}
      submitTimeout={3000}
      submitter={{
        searchConfig: {
          submitText: intl.formatMessage({ id: 'button.confirm' }),
          resetText: intl.formatMessage({ id: 'button.cancel' }),
        },
      }}
      modalProps={{
        className: 'system-editor',
        destroyOnHidden: true,
        maskClosable: false,
        onCancel: () => {
          props.onCancel();
        },
      }}
      onFinish={async (values: API.User) => {
        if(props.id && !window.confirm(values.password?msg('permissions.passwordConfirm'):msg('permissions.userConfirm'))) return false;
        values.status = values.statusChecked ? 1 : 0;
        delete values.statusChecked;
        values.password = values.password
          ? await Util.encryptPassword(values.password)
          : undefined;

        if (props.id) {
          if (userData?.roles) {
            const roles = values.roles!;
            for (let i = 0; i < roles.length; i++) {
              for (let j = 0; j < userData?.roles?.length; j++) {
                if (roles[i].role_id === userData?.roles[j].role_id) {
                  roles[i].id = userData?.roles[j].id;
                  break;
                }
              }
            }
            values.roles = roles;
          }
          await updateUser(props.id, values);
        } else {
          await addUser(values);
        }

        message.success(
          intl.formatMessage({ id: 'component.message.success.save' }),
        );
        props.onSuccess();
        return true;
      }}
      initialValues={{ statusChecked: true }}
    >
      <ProFormText
        name="username"
        label={intl.formatMessage({ id: 'pages.system.user.form.username' })}
        placeholder={intl.formatMessage({
          id: 'pages.system.user.form.username.placeholder',
        })}
        rules={[
          {
            required: true,
            message: intl.formatMessage({
              id: 'pages.system.user.form.username.required',
            }),
          },
          {
            // 正则说明：
            // ^[a-zA-Z] : 必须以英文字母开头
            // [a-zA-Z0-9]* : 后续可以是任意数量的字母或数字
            // $ : 结束
            pattern: /^[a-zA-Z][a-zA-Z0-9]*$/,
            message: msg('permissions.username'),
          },
        ]}
        colProps={{ xs: 24, sm: 12 }}
      />
      <ProFormText.Password
        name="password"
        label={intl.formatMessage({ id: 'pages.system.user.form.password' })}
        placeholder={
          props.id
            ? intl.formatMessage({
                id: 'pages.system.user.form.password.update.placeholder',
              })
            : intl.formatMessage({
                id: 'pages.system.user.form.password.placeholder',
              })
        }
        colProps={{ xs: 24, sm: 12 }}
        // 动态校验规则
        rules={[
          {
            required: !props.id, // 如果没有 id (新增)，则为必填；有 id (更新) 则为可选
            message: intl.formatMessage({
              id: 'pages.system.user.form.password.placeholder',
            }), // 提示文字
          },
          {
            min: 8,
            message: msg('permissions.password'),
          },
        ]}
      />
      <ProFormText
        name="name"
        label={intl.formatMessage({ id: 'pages.system.user.form.name' })}
        placeholder={intl.formatMessage({
          id: 'pages.system.user.form.name.placeholder',
        })}
        rules={[
          {
            required: true,
            message: intl.formatMessage({
              id: 'pages.system.user.form.name.required',
            }),
          },
        ]}
        colProps={{ xs: 24, sm: 12 }}
      />
      <Col xs={24} sm={12}>
        <ProFormItem
          name="roles"
          label={intl.formatMessage({ id: 'pages.system.user.form.roles' })}
          rules={[
            {
              required: true,
              message: intl.formatMessage({
                id: 'pages.system.user.form.roles.required',
              }),
            },
          ]}
        >
          <RoleSelect
            placeholder={intl.formatMessage({
              id: 'pages.system.user.form.roles.placeholder',
            })}
          />
        </ProFormItem>
      </Col>
      <ProFormText
        name="email"
        label={intl.formatMessage({ id: 'pages.system.user.form.email' })}
        placeholder={intl.formatMessage({
          id: 'pages.system.user.form.email.placeholder',
        })}
        colProps={{ xs: 24, sm: 12 }}
        rules={[
          {
            type: 'email',
            message: msg('common.invalidEmail'),
          },
        ]}
      />
      <ProFormText
        name="phone"
        label={intl.formatMessage({ id: 'pages.system.user.form.phone' })}
        placeholder={intl.formatMessage({
          id: 'pages.system.user.form.phone.placeholder',
        })}
        colProps={{ xs: 24, sm: 12 }}
        // disabled={!!props.id}
        rules={[
          {
            // 正则表达式：1开头，第二位是3-9，后面跟着9位数字
            pattern: /^1[3-9]\d{9}$/,
            message: msg('common.invalidPhone'),
          },
        ]}
      />
      <ProFormTextArea
        name="remark"
        label={intl.formatMessage({ id: 'pages.system.user.form.remark' })}
        fieldProps={{ rows: 2 }}
        colProps={{ span: 24 }}
      />
      <ProFormSwitch
        name="statusChecked"
        label={intl.formatMessage({ id: 'pages.system.user.form.status' })}
        fieldProps={{
          checkedChildren: intl.formatMessage({
            id: 'pages.system.user.form.status.activated',
          }),
          unCheckedChildren: intl.formatMessage({
            id: 'pages.system.user.form.status.freezed',
          }),
        }}
        colProps={{ xs: 24, sm: 12 }}
      />
    </ModalForm>
  );
};

export default UserModal;
