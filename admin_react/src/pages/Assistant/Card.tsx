import { useIntl } from '@umijs/max';
import { msg } from '@/i18n';
import { Component, createContext, useContext, type ReactNode } from 'react';
import { registerCatalog, XCard } from '@ant-design/x-card';
import { Alert, Button, Space, Tag } from 'antd';
import MenuTree from '../system/Role/components/MenuTree';
import type { Grant } from '../system/Role/permissions';
import { capability, isQueryCard, type Surface, type Role, type Diff } from './surface';
import { toolLabel } from './skills';
import { AdminQuery } from './Review';
import styles from './index.less';

// 本地目录只接受经过 surface.ts 完整校验的指令，组件拿不到 API 客户端。
registerCatalog({
  $id: capability.catalogId,
  components: {
    AdminQuery: { type: 'object', required: ['value'] },
    RoleResult: { type: 'object', required: ['value'] },
    MenuDiff: { type: 'object', required: ['value'] },
  },
});
type Props = {
  card: Surface;
  selectedTask: boolean;
  expanded: boolean;
  status?: string;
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
        ? msg('cards.empty')
        : ids.length > shown.length
          ? msg('cards.more', { count: ids.length - shown.length })
          : ''}
    </Space>
  );
}

/** 编辑只改变宿主草稿，历史角色数据始终作为对照基线。 */
function RoleResult({ value }: { value: Role }) {
  const {
    expanded,
    selectedTask,
    roots,
    editable,
    selected,
    change,
    submit,
    disabled,
  } = useContext(Host)!;
  if (!value) return null;
  if (selectedTask)
    return (
      <strong>
        {msg('cards.summary', { name: value.name, count: value.menus.length })}
      </strong>
    );
  const ids = selected ?? new Set(value.menus.map(String));
  const added = [...ids].map(Number).filter((id) => !value.menus.includes(id));
  const removed = value.menus.filter((id) => !ids.has(String(id)));
  return (
    <>
      <strong>
        {msg('cards.role', { name: value.name, id: value.id })}
      </strong>
      <div>
        {msg('cards.granted', { count: value.menus.length })} <Items ids={value.menus} />
      </div>
      {expanded &&
        editable &&
        (roots.length ? (
          <fieldset disabled={disabled} className={styles.editor}>
            <legend>{msg('cards.adjust')}</legend>
            <MenuTree roots={roots} selected={ids} onChange={change} />
          </fieldset>
        ) : (
          <small>{msg('cards.none')}</small>
        ))}
      {!!(added.length + removed.length) && (
        <div>
          {msg('cards.add')} <Items ids={added} /> {msg('common.removed')} <Items ids={removed} />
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
            {msg('cards.create')}
          </Button>
        )}
        {ids.size > 200 && <span>{msg('cards.limit')}</span>}
        <Button disabled={disabled} onClick={() => submit()}>
          {msg('cards.reload')}
        </Button>
      </Space>
    </>
  );
}

/** 差异卡只能打开原审批弹窗，不能直接写入。 */
function MenuDiff({ value }: { value: Diff }) {
  const { review, selectedTask } = useContext(Host)!;
  if (!value) return null;
  if (selectedTask)
    return (
      <strong>
        {msg('cards.diff', {
          added: value.after.filter((id) => !value.before.includes(id)).length,
          removed: value.before.filter((id) => !value.after.includes(id)).length,
        })}
      </strong>
    );
  return (
    <>
      <strong>{msg('cards.draft')}</strong>
      <div>
        {msg('common.added')}{' '}
        <Items ids={value.after.filter((id) => !value.before.includes(id))} />
      </div>
      <div>
        {msg('common.removed')}{' '}
        <Items ids={value.before.filter((id) => !value.after.includes(id))} />
      </div>
      {review && <Button onClick={review}>{msg('cards.review')}</Button>}
    </>
  );
}
const components = { RoleResult, MenuDiff, AdminQuery };
class Boundary extends Component<{ children: ReactNode }> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  render() {
    return this.state.failed ? (
      <Alert type="warning" title={msg('cards.error')} />
    ) : (
      this.props.children
    );
  }
}

/** 每张不可变卡片独立处理渲染异常，审批入口由外层会话保留。 */
export default function Card(props: Props) {
  useIntl();
  const { card, expanded, status, open } = props;
  if (!expanded && isQueryCard(card)) {
    return (
      <Button id={'open-' + card.id} type="link" onClick={open}>
        {toolLabel(card.data.tool)} · {msg(props.selectedTask ? 'cards.workspace' : 'cards.open')}
      </Button>
    );
  }
  return (
    <section className={styles.card} data-active={props.selectedTask}>
      {status && <small>{status}</small>}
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
        {expanded
          ? msg('cards.chat')
          : props.selectedTask
            ? msg('cards.workspace')
            : msg('cards.open')}
      </Button>
    </section>
  );
}
