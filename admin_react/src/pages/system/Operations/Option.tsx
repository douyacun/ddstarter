import { msg } from '@/i18n';
import { Badge, Form, Input } from 'antd';
import type { OptionItem } from '@ddstarter/proto/system/v1/system_pb';
import { operations } from '@/services/system/rpc';
import Records, { columns, enabledColumn, required } from './Records';

type Values = Pick<OptionItem, 'label' | 'content' | 'enabled'>;

/** 仅编辑已有配置，编码和版本使用原记录。 */
export default function Option({ write }: { write: boolean }) {
  return (
    <Records<OptionItem, Values>
      mobileColumns={[
        { title: msg('records.name'), ellipsis: true, render: (_, row) => (
          <>{row.label}<small className="row-note">{row.code}</small></>
        ) },
        { title: msg('common.status'), width: 74, render: (_, row) => (
          <Badge status={row.enabled ? 'success' : 'default'} text={row.enabled ? msg('common.enable') : msg('common.inactive')} />
        ) },
      ]}
      description={msg('records.hint')}
      list={operations.listSettings}
      columns={[
        ...columns<OptionItem>({ label: msg('records.name'), code: msg('records.key'), content: msg('records.value') }),
        enabledColumn,
      ]}
      editor={
        write
          ? {
              name: msg('home.settings'),
              save: (row, v, confirm) =>
                confirm(msg('records.save', { name: v.label }), () =>
                  operations.saveSetting({
                    item: {
                      id: row.id,
                      revision: row.revision,
                      category: row.category,
                      code: row.code,
                      label: v.label,
                      content: v.content,
                      enabled: v.enabled,
                    },
                  })
                ),
              fields: (
                <>
                  <Form.Item label={msg('records.code')} name="code">
                    <Input disabled />
                  </Form.Item>
                  <Form.Item label={msg('records.display')} name="label" rules={required}>
                    <Input maxLength={128} />
                  </Form.Item>
                  <Form.Item label={msg('records.value')} name="content" rules={required}>
                    <Input.TextArea rows={3} maxLength={1024} />
                  </Form.Item>
                </>
              ),
            }
          : undefined
      }
    />
  );
}
