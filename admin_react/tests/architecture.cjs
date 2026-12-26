const { test } = require('node:test');
const assert = require('node:assert/strict');
const { scan } = require('./check-architecture.cjs');

const page = 'src/pages/system/Role/index.tsx';
const service = 'src/services/system/role.ts';
for (const [label, file, source, rule] of [
  ['业务页调用服务', page, "import {fetchRole} from '@/services/system/role'"],
  ['本页私有组件', page, "import SaveForm from './components/SaveForm'"],
  ['协议类型', page, "import type {Role} from '@ddstarter/proto/system/v1/system_pb'"],
  ['服务使用统一客户端', service, "import {roles} from './rpc'"],
  ['未登记目录', 'src/helpers/a.ts', 'export {}', 'R01'],
  ['复制协议', 'src/services/test_pb.ts', 'export {}', 'R01'],
  ['反向依赖', service, "export * from '@/pages/system/Role'", 'R02'],
  ['相对路径', service, "const panel = require('../../components/Footer')", 'R02'],
  ['跨页动态加载', page, "const p = import('../User/components/SaveForm')", 'R03'],
  ['跨页类型', page, "import type {X} from 'src/pages/system/Menu/types'", 'R03'],
  ['协议值', page, "import {type Role, RoleService} from '@ddstarter/proto/system/v1/system_pb'", 'R04'],
  ['别名', page, "import {createClient as build} from '@connectrpc/connect'", 'R04'],
  ['函数绑定', page, "const send=fetch.bind(window)", 'R04'],
  ['请求引用', page, "const send = window.fetch; send('/')", 'R04'],
  ['解构请求', page, "const {fetch:send} = globalThis", 'R04'],
  ['页面请求', page, "window.fetch('/api')", 'R04'],
  ['动态调用', page, "window['fetch']('/api')", 'R04'],
  ['服务绕过拦截器', service, "import {createClient as build} from '@connectrpc/connect'", 'R04'],
  ['仅允许一次原有调用', 'src/pages/Assistant/Navigation.tsx', 'createClient(AgentService, transport);createClient(AgentService, transport)', 'R04'],
  ['服务绕过统一请求', service, "import {request as send} from '@umijs/max'", 'R04'],
  ['服务导入独立网络库', service, "import axios from 'axios'", 'R04'],
  ['括号写入 HTML', page, "el['innerHTML'] = text", 'R05'],
  ['执行模型输出', page, 'eval(text)', 'R05'],
  ['注入 HTML', page, 'const x = <div dangerouslySetInnerHTML={{__html:text}} />', 'R05'],
]) {
  test(label, () => {
    const errors = scan(file, source);
    if (!rule) assert.deepEqual(errors, []);
    else assert.equal(errors.filter(e => e.includes('[' + rule + ']')).length, 1, errors.join('\n'));
  });
}
