// 使用项目的 TypeScript AST，只读解析，禁止执行待审页面或加载其模块。
const fs = require('node:fs');
const path = require('node:path').posix;
const ts = require('typescript');

const guidance = {
  R01: '按架构规范选择源码目录，生成物由共享协议提供',
  R02: '服务、共享组件和基础工具不得反向依赖页面或应用装配',
  R03: '跨页面复用通过共享组件或服务公开能力',
  R04: '请求及协议适配归 services，客户端使用统一 transport',
  R05: '禁止执行外部文本或直接写入 HTML，优先使用 React 文本渲染',
};

// 历史例外只匹配原文件、目标和具体绑定，各限一次。删除旧调用时同步删掉例外。
const exceptions = new Set([
  'src/pages/Assistant/Card.tsx R03 src/pages/system/Role/components/MenuTree default',
  'src/pages/Assistant/Card.tsx R03 src/pages/system/Role/permissions type',
  'src/pages/Assistant/Markdown.tsx R05 dangerouslySetInnerHTML={{ __html: html }}',
  'src/pages/Assistant/Navigation.tsx R04 @connectrpc/connect createClient',
  'src/pages/Assistant/Navigation.tsx R04 @ddstarter/proto/agent/v1/agent_pb AgentService',
  'src/pages/Assistant/Navigation.tsx R04 createClient(AgentService,transport)',
  'src/pages/Assistant/Navigation.tsx R04 src/services/system/rpc transport',
  'src/pages/Assistant/index.tsx R03 src/pages/system/Menu/filter menuLabels',
  'src/pages/Assistant/index.tsx R03 src/pages/system/Role/permissions grantTree,flatten',
  'src/pages/Assistant/index.tsx R04 @connectrpc/connect ConnectError,Code',
  'src/pages/Assistant/skills.ts R04 @bufbuild/protobuf getOption,hasOption',
  'src/pages/Assistant/skills.ts R04 @ddstarter/proto/common/v1/access_pb access',
  'src/pages/Assistant/skills.ts R04 @ddstarter/proto/mcp/v1/role_tools_pb tool',
  'src/pages/Assistant/skills.ts R04 @ddstarter/proto/system/v1/system_pb file_system_v1_system',
  'src/pages/Welcome.tsx R04 src/services/system/rpc operations',
  'src/pages/system/Operations/Audit.tsx R04 src/services/system/rpc operations',
  'src/pages/system/Operations/Login.tsx R04 src/services/system/rpc operations',
  'src/pages/system/Operations/Option.tsx R04 src/services/system/rpc operations',
  'src/pages/system/Operations/Records.tsx R04 src/services/system/rpc numberOf',
  'src/pages/system/Operations/Session.tsx R04 src/services/system/rpc operations,numberOf',
  'src/pages/system/Operations/index.tsx R03 src/pages/system/User default',
  'src/pages/system/Role/components/SaveForm.tsx R03 src/pages/system/Menu/filter menuLabels',
  'src/utils/util.ts R02 src/services/system/rpc account',
  'src/utils/util.ts R04 src/services/system/rpc account',
]);

function resolve(file, spec) {
  const raw = spec.split(/[?#]/)[0];
  const target = raw.startsWith('@/') ? 'src/' + raw.slice(2)
    : raw.startsWith('.') ? path.join(path.dirname(file), raw) : raw;
  return path.normalize(target).replace(/\.[cm]?[jt]sx?$/, '').replace(/\/index$/, '');
}

function page(target) {
  const [, , group, child] = target.split('/');
  return ['system', 'user'].includes(group) ? group + '/' + child : group;
}

// 从同一 import 中分离类型与值，别名仍按提供方的原名审查。
function bindings(node) {
  if (ts.isExportDeclaration(node)) {
    if (node.isTypeOnly) return [];
    if (node.exportClause && ts.isNamedExports(node.exportClause)) {
      return node.exportClause.elements.filter(e => !e.isTypeOnly).map(e => (e.propertyName || e.name).text);
    }
    return ['*'];
  }
  if (!ts.isImportDeclaration(node) || !node.importClause) return ['*'];
  const clause = node.importClause;
  if (clause.isTypeOnly) return [];
  const names = clause.name ? ['default'] : [];
  const named = clause.namedBindings;
  if (named && ts.isNamedImports(named)) {
    for (const e of named.elements) if (!e.isTypeOnly) names.push((e.propertyName || e.name).text);
  } else if (named) names.push('*');
  return names;
}

function scan(file, text) {
  const src = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  const errors = [];
  const used = new Set();
  const inLayer = layer => file.startsWith('src/' + layer + '/');
  function report(node, rule, detail) {
    const key = [file, rule, detail].join(' ');
    if (exceptions.has(key) && !used.has(key)) {
      used.add(key);
      return;
    }
    const line = src.getLineAndCharacterOfPosition(node.getStart(src)).line + 1;
    errors.push(file + ':' + line + ' [' + rule + '] ' + guidance[rule]);
  }
  if (file.startsWith('src/') && !/^src\/(components|locales|pages|services|utils)\//.test(file)
      && !/^src\/(access\.ts|app\.tsx|global\.style\.ts|global\.tsx|i18n\.ts|loading\.tsx|service-worker\.js|typings\.d\.ts)$/.test(file)) {
    report(src, 'R01', 'layout');
  }
  if (/(_pb|\.gen)\.[cm]?[jt]sx?$/.test(file)) report(src, 'R01', 'generated');
  for (const diagnostic of src.parseDiagnostics) {
    errors.push(file + ' 语法错误 ' + ts.flattenDiagnosticMessageText(diagnostic.messageText, ' '));
  }
  function dependency(node, spec) {
    const target = resolve(file, spec);
    const names = bindings(node);
    const detail = target + ' ' + (names.join(',') || 'type');
    const toPages = target === 'src/pages' || target.startsWith('src/pages/');
    const base = inLayer('services') || inLayer('utils') || inLayer('locales');
    if ((base || inLayer('components')) && (toPages || /^src\/(app|access|global|loading)$/.test(target))
        || base && /^src\/components(\/|$)/.test(target)
        || (inLayer('utils') || inLayer('locales')) && /^src\/services(\/|$)/.test(target)) {
      report(node, 'R02', detail);
    }
    if (inLayer('pages') && toPages && page(file) !== page(target)
        && target !== 'src/pages/system/MobileTable') report(node, 'R03', detail);
    const direct = /^(axios|umi-request)(\/|$)/.test(target)
      || ['umi', '@umijs/max'].includes(target) && names.some(n => ['request', 'useRequest', '*'].includes(n));
    const factory = target === '@connectrpc/connect-web'
      || target === '@connectrpc/connect' && names.some(n => n === 'createClient' || n === '*');
    const protocol = /^(@connectrpc\/|@bufbuild\/|@ddstarter\/proto(\/|$))/.test(target)
      || target === 'src/services/system/rpc';
    if (names.length && (direct || factory && file !== 'src/services/system/rpc.ts'
        || protocol && !inLayer('services'))) report(node, 'R04', detail);
    if (target.includes('proto/gen/') || target.startsWith('src/gen/')) report(node, 'R01', target);
  }
  function property(node) {
    if (ts.isPropertyAccessExpression(node)) return node.name.text;
    if (ts.isElementAccessExpression(node) && ts.isStringLiteralLike(node.argumentExpression)) return node.argumentExpression.text;
    return '';
  }
  function visit(node) {
    // 在读取浏览器请求函数时检查，避免赋值、解构或 bind 后失去原名称。
    if (file !== 'src/services/system/rpc.ts') {
      const globals = ['window', 'globalThis', 'self'];
      const requests = ['fetch', 'XMLHttpRequest'];
      const direct = (ts.isCallExpression(node.parent ?? node) || ts.isNewExpression(node.parent ?? node))
        && node.parent?.expression === node;
      if (['bind', 'call', 'apply'].includes(property(node)) && requests.includes(node.expression.getText(src)))
        report(node, 'R04', node.getText(src));
      if (!direct && requests.includes(property(node)) && globals.includes(node.expression.getText(src)))
        report(node, 'R04', node.getText(src));
      if (ts.isVariableDeclaration(node) && node.initializer) {
        const value = node.initializer.getText(src);
        if (requests.includes(value) || globals.includes(value) && ts.isObjectBindingPattern(node.name)
            && node.name.elements.some(e => requests.includes((e.propertyName || e.name).text)))
          report(node, 'R04', node.getText(src));
      }
    }
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier) {
      dependency(node, node.moduleSpecifier.text);
    } else if (ts.isImportEqualsDeclaration(node) && ts.isExternalModuleReference(node.moduleReference)) {
      dependency(node, node.moduleReference.expression.text);
    } else if (ts.isCallExpression(node) || ts.isNewExpression(node)) {
      const fn = node.expression;
      const name = ts.isIdentifier(fn) ? fn.text : property(fn);
      if (fn.kind === ts.SyntaxKind.ImportKeyword || name === 'require') {
        const arg = node.arguments?.[0];
        if (arg && ts.isStringLiteralLike(arg)) dependency(node, arg.text);
        else report(node, 'R04', '动态模块路径需显式声明');
      }
      if (['eval', 'Function', 'insertAdjacentHTML'].includes(name)) report(node, 'R05', name);
      if (file !== 'src/services/system/rpc.ts' && ['fetch', 'XMLHttpRequest', 'createClient', 'createConnectTransport'].includes(name)) {
        report(node, 'R04', node.expression.getText(src) + '(' + node.arguments?.map(a => a.getText(src)).join(',') + ')');
      }
    } else if (ts.isJsxAttribute(node) && node.name.getText(src) === 'dangerouslySetInnerHTML') {
      report(node, 'R05', node.getText(src));
    } else if (ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.EqualsToken
        && ['innerHTML', 'outerHTML'].includes(property(node.left))) {
      report(node, 'R05', property(node.left));
    }
    ts.forEachChild(node, visit);
  }
  visit(src);
  return errors;
}

if (require.main === module) {
  const errors = [];
  for (const dir of ['src', 'config']) {
    for (const raw of fs.readdirSync(dir, { recursive: true })) {
      const rel = raw.replaceAll('\\', '/');
      if (/^\.umi(?:-production|-test)?\//.test(rel) || !/\.[cm]?[jt]sx?$/.test(rel)
          || /\.(spec|test)\.[cm]?[jt]sx?$/.test(rel)) continue;
      const file = dir + '/' + rel;
      if (fs.lstatSync(file).isSymbolicLink()) errors.push(file + ' [R01] 源文件不允许软链接');
      else errors.push(...scan(file, fs.readFileSync(file, 'utf8')));
    }
  }
  if (errors.length) {
    console.error(errors.join('\n'));
    process.exitCode = 1;
  } else console.log('后台架构检查通过');
}
module.exports = { scan };
