import { msg } from '@/i18n';
import React, {useState, useEffect, useRef} from 'react';
import {useIntl} from '@umijs/max';
import {message, Modal} from 'antd';
import type {ProFormInstance} from '@ant-design/pro-components';
import {addMenu, getMenu, updateMenu} from '@/services/system/menu';
import MenuForm from './MenuForm';
import ResourceForm from './ResourceForm';

type MenuModalProps = {
  onSuccess: () => void;
  onCancel: () => void;
  visible: boolean;
  id?: number;
  parentID?: number;
  title: string;
};

/** 根据目标编号加载菜单并提交完整的资源列表。 */
const MenuModal: React.FC<MenuModalProps> = (props: MenuModalProps) => {
  const intl = useIntl();
  const menuFormRef = useRef<ProFormInstance<API.Menu> | undefined>(undefined);
  const resourceFormRef = useRef<ProFormInstance<API.Menu> | undefined>(undefined);
  const [formData, setFormData] = useState<API.Menu>({});

  useEffect(() => {
    if (!props.visible) {
      return;
    }

    menuFormRef.current?.resetFields();
    resourceFormRef.current?.resetFields();
    if (props.parentID) {
      getMenu(props.parentID).then((res) => {
        menuFormRef.current?.setFieldValue('parent_name', `${res.data?.name}`);
      });
    }

    if (props.id) {
      getMenu(props.id).then(async (res) => {
        if (res.data) {
          const data = res.data;
          data.statusChecked = data.status === 1;
          menuFormRef.current?.setFieldsValue(data);
          resourceFormRef.current?.setFieldsValue(data);
          setFormData(data);
        }
      });
    }
  }, [props.visible, props.id, props.parentID]);

  const handleFinish = async () => {
    const menu = await menuFormRef.current?.validateFields();
    if (menu) {
      menu.parent_id = props.parentID;
      menu.status = menu.statusChecked ? 1 : 0;
      delete menu.statusChecked;
      delete menu.parent_name;

      const resource = await resourceFormRef.current?.validateFields();
      if (resource) {
        menu.resources = resource?.resources;
      }

      if (props.id) {
        if(!window.confirm(msg('permissions.menuConfirm')))return;
        delete formData.resources;
        await updateMenu(props.id, {...formData, ...menu});
      } else {
        await addMenu(menu);
      }
      message.success(intl.formatMessage({id: 'component.message.success.save'}));
      props.onSuccess();
    }
  };

  return (
    <Modal className="system-editor"
      open={props.visible}
      title={props.title}
      width={800}
      destroyOnHidden={true}
      maskClosable={false}
      okText={intl.formatMessage({id: 'button.confirm'})}
      cancelText={intl.formatMessage({id: 'button.cancel'})}
      onOk={async () => {
        try {
          await handleFinish();
        } catch {
          message.error(intl.formatMessage({id: 'component.message.error.save'}));
        }
      }}
      onCancel={props.onCancel}
    >
      <MenuForm
        formRef={menuFormRef}
        typeDisabled={!!((!props.parentID) || props.id)}
      />
      <ResourceForm formRef={resourceFormRef}/>
    </Modal>
  );
};

export default MenuModal;
