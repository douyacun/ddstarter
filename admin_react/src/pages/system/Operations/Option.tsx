import { Button, Form, Input } from 'antd';
import type { OptionItem } from '@/gen/system/v1/system_pb';
import { operations } from '@/services/system/rpc';
import Records, { columns, enabledColumn, required } from './Records';

type Values = Pick<OptionItem, 'category' | 'code' | 'label' | 'content' | 'enabled'>;

/** 系统配置仅允许编辑，字典项可增删，两者调用各自的授权接口。 */
export default function Option({ write, dictionary }: { write: boolean; dictionary: boolean }) {
  const save = dictionary ? operations.saveDictionary : operations.saveSetting;
  return (
    <Records<OptionItem, Values>
      title={dictionary ? '数据字典' : '系统配置'}
      description={
        dictionary
          ? '按分组维护业务选项，同一组内编码唯一。'
          : '标题和公告对登录用户公开，保存后刷新工作台即可查看。请勿填写密钥。'
      }
      list={dictionary ? operations.listDictionary : operations.listSettings}
      columns={[
        ...columns<OptionItem>(
          dictionary
            ? {
                category: '分组',
                code: '编码',
                label: '显示名称',
                content: '值',
              }
            : { label: '配置名称', code: '配置键', content: '配置内容' }
        ),
        enabledColumn,
      ]}
      action={
        dictionary && write
          ? (r, confirm) => (
              <Button
                type="link"
                danger
                onClick={() =>
                  confirm('确认删除字典项「' + r.label + '」？', () =>
                    operations.saveDictionary({ item: r, remove: true })
                  )
                }
              >
                删除
              </Button>
            )
          : undefined
      }
      editor={
        write
          ? {
              name: dictionary ? '字典项' : '系统配置',
              create: dictionary,
              save: (row, v, confirm) =>
                confirm('确认保存「' + v.label + '」？', () =>
                  save({
                    item: {
                      id: row?.id,
                      revision: row?.revision,
                      category: row?.category ?? v.category,
                      code: row?.code ?? v.code,
                      label: v.label,
                      content: v.content,
                      enabled: v.enabled,
                    },
                  })
                ),
              fields: (row) => fields(dictionary, row),
            }
          : undefined
      }
    />
  );
}

function fields(dictionary: boolean, row?: OptionItem) {
  return (
    <>
      {dictionary && (
        <Form.Item label="字典分组" name="category" rules={required}>
          <Input maxLength={48} disabled={!!row} />
        </Form.Item>
      )}
      <Form.Item label="编码" name="code" rules={required}>
        <Input maxLength={64} disabled={!!row} />
      </Form.Item>
      <Form.Item label="显示名称" name="label" rules={required}>
        <Input maxLength={128} />
      </Form.Item>
      <Form.Item label={dictionary ? '字典值' : '配置内容'} name="content" rules={required}>
        <Input.TextArea rows={3} maxLength={1024} />
      </Form.Item>
    </>
  );
}
