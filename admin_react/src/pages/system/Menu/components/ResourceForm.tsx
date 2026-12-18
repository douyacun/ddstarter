import React from 'react';
import {useIntl} from '@umijs/max';
import {ProFormList, ProFormText, ProForm} from '@ant-design/pro-components';
import type {ProFormInstance} from '@ant-design/pro-components';

type ResourceFormProps = {
  formRef: React.RefObject<ProFormInstance<API.Menu> | undefined>;
};

/** 编辑资源的 RPC 全名，权限编码由服务端推导。 */
const ResourceForm: React.FC<ResourceFormProps> = (props: ResourceFormProps) => {
  const intl = useIntl();

  return (
    <ProForm<API.Menu> formRef={props.formRef} grid={true} submitter={false}>
      <ProForm.Group title={intl.formatMessage({id: 'pages.system.menu.resource.form.title'})}>
        <ProFormList
          name="resources"
          copyIconProps={false}
          creatorButtonProps={{
            creatorButtonText: intl.formatMessage({id: 'button.add'}),
          }}
          alwaysShowItemLabel={false}
        >
          <ProForm.Group key="id">
            <ProFormText
              label={intl.formatMessage({id: 'pages.system.menu.resource.form.path'})}
              name="path"
              rules={[{ required: true, whitespace: true }]}
              placeholder={intl.formatMessage({
                id: 'pages.system.menu.resource.form.path.placeholder',
              })}
              colProps={{
                span: 24,
              }}
            />
          </ProForm.Group>
        </ProFormList>
      </ProForm.Group>
    </ProForm>
  );
};

export default ResourceForm;
