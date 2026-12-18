import { Component, createContext, useContext, type ReactNode } from 'react';
import { registerCatalog, XCard } from '@ant-design/x-card';
import { Alert, Button, Space, Tag } from 'antd';
import MenuTree from '../system/Role/components/MenuTree';
import type { Grant } from '../system/Role/permissions';
import { capability, type Surface, type Role, type Diff } from './surface';
import styles from './index.less';

// 本地目录只接受经过 surface.ts 完整校验的指令，组件拿不到 API 客户端。
registerCatalog({
  $id: capability.catalogId,
  components: {
    RoleResult: { type: 'object', required: ['value'] },
    MenuDiff: { type: 'object', required: ['value'] },
  },
});
type Props = {
  card: Surface;
  expanded: boolean;
  status: string;
  roots: Grant[];
  labels: Map<string, string>;
  disabled: boolean;
  editable: boolean;
  selected?: Set<string>;
  change: (ids: Set<string>) => void;
  submit: (ids?: Set<string>) => void;
  open: () => void;
  review?: () => void;
};
const Host = createContext<Props | null>(null);

function Items({ ids }: { ids: number[] }) {
  const { labels, expanded } = useContext(Host)!;
  const shown = expanded ? ids : ids.slice(0, 5);
  return (
    <Space wrap>
      {shown.map((id) => (
        <Tag key={id}>{labels.get(String(id)) ?? '#' + id}</Tag>
      ))}
      {!ids.length
        ? '无'
        : ids.length > shown.length
        ? '另有 ' + (ids.length - shown.length) + ' 项'
        : ''}
    </Space>
  );
}

/** 编辑只改变宿主草稿，历史角色数据始终作为对照基线。 */
function RoleResult({ value }: { value: Role }) {
  const { expanded, roots, editable, selected, change, submit, disabled } =
    useContext(Host)!;
  if (!value) return null;
  const ids = selected ?? new Set(value.menus.map(String));
  const added = [...ids].map(Number).filter((id) => !value.menus.includes(id));
  const removed = value.menus.filter((id) => !ids.has(String(id)));
  return (
    <>
      <strong>
        {value.name} · 角色 #{value.id}
      </strong>
      <div>
        已授权 {value.menus.length} 项 <Items ids={value.menus} />
      </div>
      {expanded &&
        editable &&
        (roots.length ? (
          <fieldset disabled={disabled} className={styles.editor}>
            <legend>调整菜单范围</legend>
            <MenuTree roots={roots} selected={ids} onChange={change} />
          </fieldset>
        ) : (
          <small>暂无可编辑菜单，当前仅展示角色快照。</small>
        ))}
      {!!(added.length + removed.length) && (
        <div>
          草稿新增 <Items ids={added} /> 移除 <Items ids={removed} />
        </div>
      )}
      <Space wrap>
        {expanded && editable && (
          <Button
            type="primary"
            disabled={
              disabled ||
              !roots.length ||
              !(added.length + removed.length) ||
              ids.size > 200
            }
            onClick={() => submit(ids)}
          >
            生成变更草案
          </Button>
        )}
        {ids.size > 200 && <span>最多选择 200 项</span>}
        <Button disabled={disabled} onClick={() => submit()}>
          重新查询
        </Button>
      </Space>
    </>
  );
}

/** 差异卡只能打开原审批弹窗，不能直接写入。 */
function MenuDiff({ value }: { value: Diff }) {
  const { review } = useContext(Host)!;
  if (!value) return null;
  return (
    <>
      <strong>菜单变更草案</strong>
      <div>
        新增{' '}
        <Items ids={value.after.filter((id) => !value.before.includes(id))} />
      </div>
      <div>
        移除{' '}
        <Items ids={value.before.filter((id) => !value.after.includes(id))} />
      </div>
      {review && <Button onClick={review}>核对变更</Button>}
    </>
  );
}
const components = { RoleResult, MenuDiff };
class Boundary extends Component<{ children: ReactNode }> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  render() {
    return this.state.failed ? (
      <Alert type="warning" title="卡片无法显示，请查看对话文本" />
    ) : (
      this.props.children
    );
  }
}

/** 每张不可变卡片独立处理渲染异常，审批入口由外层会话保留。 */
export default function Card(props: Props) {
  const { card, expanded, status, open } = props;
  return (
    <section className={styles.card}>
      <small>
        {status} · {expanded ? '工作台' : '任务摘要'}
      </small>
      <Boundary>
        <Host.Provider value={props}>
          <XCard.Box components={components} commands={card.commands}>
            <XCard.Card id={card.id} />
          </XCard.Box>
        </Host.Provider>
      </Boundary>
      <Button
        id={(expanded ? 'back-' : 'open-') + card.id}
        type="link"
        onClick={open}
      >
        {expanded ? '定位到对话' : '在工作台打开'}
      </Button>
    </section>
  );
}
