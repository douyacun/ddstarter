import { Button, Form, Input, Switch } from 'antd';
import type { ManagedMember } from '@/gen/system/v1/system_pb';
import { operations } from '@/services/system/rpc';
import { saveMember, deleteMember } from '@/services/member/member';
import Records, { columns, enabledColumn, required } from './Records';

/** 会员编辑和注销分别鉴权，编辑保留列表版本。 */
export default function Member({ write, remove }: { write: boolean; remove: boolean }) {
  return (
    <Records<ManagedMember, Parameters<typeof saveMember>[1]>
      title="会员管理"
      description="维护终端账号、登录状态和会员助手授权。"
      list={operations.listMembers}
      columns={[
        ...columns<ManagedMember>({ account: '登录账号', name: '显示名称' }),
        {
          title: '微信',
          dataIndex: 'wechat',
          render: (v) => (v ? '已绑定' : '未绑定'),
        },
        {
          title: '助手',
          dataIndex: 'assistant',
          render: (v) => (v ? '已授权' : '未授权'),
        },
        ...columns<ManagedMember>({ time: '注册时间' }),
        enabledColumn,
      ]}
      action={
        remove
          ? (r, confirm) => (
              <Button
                type="link"
                danger
                onClick={() =>
                  confirm('确认注销 ' + r.account + '？设备将全部下线，账号保留且不可复用。', () =>
                    deleteMember(r)
                  )
                }
              >
                注销
              </Button>
            )
          : undefined
      }
      editor={
        write
          ? {
              name: '会员',
              create: true,
              save: (person, v, confirm) =>
                confirm(
                  '确认保存会员 ' +
                    (person?.account || v.account) +
                    '？' +
                    (!v.enabled || (person && v.password) ? '停用或重置密码将让所有设备下线。' : ''),
                  () => saveMember(person, v)
                ),
              fields,
            }
          : undefined
      }
    />
  );
}

function fields(person?: ManagedMember) {
  return (
    <>
      <Form.Item
        label="登录账号"
        name="account"
        rules={
          person
            ? []
            : [
                ...required,
                {
                  pattern: /^[a-zA-Z0-9_]{4,32}$/,
                  message: '请输入 4 至 32 位字母、数字或下划线',
                },
              ]
        }
      >
        <Input disabled={!!person} />
      </Form.Item>
      <Form.Item label="显示名称" name="name" rules={required}>
        <Input maxLength={48} />
      </Form.Item>
      <Form.Item
        label={person ? '重置密码（留空保留）' : '登录密码'}
        name="password"
        rules={[{ required: !person, min: 8, message: '密码至少 8 位' }]}
      >
        <Input.Password autoComplete="new-password" />
      </Form.Item>
      <Form.Item name="assistant" initialValue={false} label="允许使用会员助手" valuePropName="checked">
        <Switch />
      </Form.Item>
    </>
  );
}
