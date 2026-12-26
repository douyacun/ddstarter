// 只解析源码，不执行页面。脚本按 TS AST 检查，模板按 Vue 节点检查。
const fs = require('node:fs');
const path = require('node:path').posix;
const ts = require('typescript');
const { parse } = require('@vue/compiler-sfc');

const api = 'src/platform/api.ts';
const featureRoots = ['account', 'assistant'];
const roots = ['pages', 'platform', 'components', ...featureRoots];
const network = new Set(['request', 'uploadFile', 'downloadFile', 'connectSocket', 'login']);
const writes = new Set(['setStorage', 'setStorageSync', 'setItem', 'saveFile', 'saveFileSync', 'writeFile', 'writeFileSync', 'appendFile', 'appendFileSync']);
const realFile = file => fs.existsSync(file) && fs.lstatSync(file).isFile();

function routes(project, pages, exists = realFile) {
  const errors = [];
  const fail = msg => errors.push('src/pages.json [M01] ' + msg);
  const packages = pages.subPackages ?? [];
  const expected = new Set([...(project.member ? ['account'] : []), ...(project.agent ? ['assistant'] : [])]);
  if (project.agent && !project.member) fail('会员助手需要会员入口');
  if (typeof project.member !== 'boolean' || typeof project.agent !== 'boolean') fail('项目开关缺失');
  if (!Array.isArray(packages) || !Array.isArray(pages.pages)) return ['src/pages.json [M01] 路由清单格式无效'];
  const seen = new Set();
  function check(root, entries) {
    if (!Array.isArray(entries) || !entries.length) return fail('缺少页面 ' + root);
    for (const entry of entries) {
      const name = entry?.path;
      if (typeof name !== 'string' || !/^[\w-]+(\/[\w-]+)*$/.test(name) || (!root && !name.startsWith('pages/'))) {
        fail('页面路径须相对当前包，主包页面放在 pages/');
        continue;
      }
      const file = 'src/' + (root ? root + '/' : '') + name + '.vue';
      if (seen.has(file) || !exists(file)) fail('重复或缺失页面 ' + file);
      seen.add(file);
    }
  }
  check('', pages.pages);
  for (const item of packages) {
    if (!expected.delete(item?.root)) fail('分包重复或未启用，请核对 project.json');
    else check(item.root, item.pages);
  }
  for (const root of expected) fail('缺失已选分包 ' + root);
  return errors;
}

function scan(file, source, project) {
  const errors = [];
  const layer = file.split('/')[1];
  function report(rule, message, line = 1) {
    errors.push(file + ':' + line + ' [' + rule + '] ' + message);
  }
  if (!roots.includes(layer) && !['src/App.vue', 'src/main.ts', 'src/env.d.ts'].includes(file))
    report('M01', '源码放在已登记的目录');
  if ((layer === 'account' && !project.member) || (layer === 'assistant' && !project.agent))
    report('M01', '未选功能不能携带分包代码');
  if (/(?:_pb|\.gen)\.[cm]?[jt]s$/.test(file)) report('M03', '禁止复制生成物');

  function dependency(spec, typeOnly, line) {
    const raw = spec.split(/[?#]/)[0];
    const target = path.normalize(raw.startsWith('@/') ? 'src/' + raw.slice(2)
      : raw.startsWith('.') ? path.join(path.dirname(file), raw) : raw);
    if (/^(@ddstarter\/proto|@bufbuild|@connectrpc|protobufjs|google-protobuf)(\/|$)/.test(target)
        || /(^|\/)proto\/gen(\/|$)/.test(target)) {
      if (spec !== '@ddstarter/proto/mobile' || !typeOnly) report('M03', '仅允许 import type 引用 @ddstarter/proto/mobile', line);
      return;
    }
    if (/^(axios|ky|node-fetch)(\/|$)/.test(target)) report('M04', '复用 platform/api 的请求和会话校验', line);
    const dest = target.split('/')[1];
    if (target.startsWith('../') || raw.startsWith('/') || /^(api_go|agent_go|admin_react)(\/|$)/.test(target)
        || target.startsWith('src/') && (
          featureRoots.includes(dest) && dest !== layer
          || dest === 'pages' && layer !== 'pages'
          || layer === 'platform' && dest === 'components'
          || file !== 'src/main.ts' && ['App.vue', 'main.ts', 'main'].includes(dest))) {
      report('M02', '禁止反向引用或跨分包加载私有实现，页面跳转使用路由', line);
    }
  }

  function script(text, offset, filename) {
    const tree = ts.createSourceFile(filename, text, ts.ScriptTarget.Latest, true);
    for (const issue of tree.parseDiagnostics) report('M01', ts.flattenDiagnosticMessageText(issue.messageText, ' '), offset + 1);
    const managers = new Set();
    const platforms = new Set(['wx', 'uni', 'localStorage', 'sessionStorage']);
    const property = expr => ts.isPropertyAccessExpression(expr) ? expr.name.text
      : ts.isElementAccessExpression(expr) && ts.isStringLiteralLike(expr.argumentExpression) ? expr.argumentExpression.text : '';
    const manager = expr => expr && ts.isCallExpression(expr)
      && property(expr.expression) === 'getFileSystemManager'
      && platforms.has(expr.expression.expression.getText(tree));
    function visit(n) {
      if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && manager(n.initializer)) managers.add(n.name.text);
      const line = () => offset + tree.getLineAndCharacterOfPosition(n.getStart(tree)).line + 1;
      if (ts.isVariableDeclaration(n) && n.initializer) {
        let value = n.initializer;
        while (ts.isParenthesizedExpression(value) || ts.isAsExpression(value) || ts.isNonNullExpression(value))
          value = value.expression;
        const keys = [];
        if (platforms.has(value.getText(tree))) {
          if (ts.isIdentifier(n.name)) platforms.add(n.name.text);
          if (ts.isObjectBindingPattern(n.name))
            for (const e of n.name.elements) keys.push((e.propertyName || e.name).text);
        } else if (platforms.has(value.expression?.getText(tree))) keys.push(property(value));
        if (keys.some(k => writes.has(k))) report('M05', '禁止提取持久化方法', line());
        if (file !== api && keys.some(k => network.has(k))) report('M04', '禁止提取请求方法', line());
      }
      if ((ts.isImportDeclaration(n) || ts.isExportDeclaration(n)) && n.moduleSpecifier) {
        dependency(n.moduleSpecifier.text, ts.isImportDeclaration(n) && n.importClause?.isTypeOnly, line());
      } else if (ts.isImportEqualsDeclaration(n) && ts.isExternalModuleReference(n.moduleReference)) {
        dependency(n.moduleReference.expression.text, false, line());
      } else if (ts.isImportTypeNode(n) && ts.isLiteralTypeNode(n.argument)) {
        dependency(n.argument.literal.text, false, line());
      } else if (ts.isCallExpression(n) || ts.isNewExpression(n)) {
        const fn = n.expression;
        const key = ts.isIdentifier(fn) ? fn.text : property(fn);
        const receiver = fn.expression?.getText(tree);
        if (fn.kind === ts.SyntaxKind.ImportKeyword || key === 'require') {
          const arg = n.arguments?.[0];
          if (arg && ts.isStringLiteralLike(arg)) dependency(arg.text, false, line());
          else report('M02', '模块路径须可静态核对', line());
        }
        if (['fetch', 'XMLHttpRequest', 'WebSocket'].includes(key)
            || file !== api && platforms.has(receiver) && network.has(key))
          report('M04', '请求与登录凭证获取集中在 platform/api.ts', line());
        if (writes.has(key) && (platforms.has(receiver)
            || manager(fn.expression) || managers.has(receiver)))
          report('M05', '页面禁止直接持久化，身份凭据只保留在内存', line());
        if (['eval', 'Function'].includes(key)) report('M06', '禁止执行动态文本', line());
      }
      ts.forEachChild(n, visit);
    }
    visit(tree);
  }

  if (file.endsWith('.vue')) {
    const { descriptor, errors: failures } = parse(source, { filename: file });
    if (failures.length) report('M01', 'Vue 文件解析失败');
    for (const block of [descriptor.script, descriptor.scriptSetup]) {
      if (!block) continue;
      if (block.src) report('M02', '禁止外置脚本绕开依赖审查');
      else script(block.content, block.loc.start.line - 1, file + '.' + (block.lang || 'js'));
    }
    function template(node) {
      if (node.type === 5) script('(' + node.content.content + ')', node.loc.start.line - 1, 'expression.ts');
      if (node.tag === 'web-view' || node.tag === 'rich-text' && layer === 'assistant')
        report('M06', '外部内容限文本及受信组件', node.loc.start.line);
      for (const prop of node.props || []) {
        if (prop.name === 'html') report('M06', '禁止 v-html', prop.loc.start.line);
        if (prop.exp && ['on', 'bind', 'if', 'else-if'].includes(prop.name))
          script(prop.name === 'on' ? prop.exp.content : '(' + prop.exp.content + ')', prop.loc.start.line - 1, 'handler.ts');
      }
      for (const child of node.children || []) template(child);
    }
    if (descriptor.template?.src) report('M02', '模板不得引用外部源文件');
    if (descriptor.template?.ast) template(descriptor.template.ast);
  } else script(source, 0, file);
  return errors;
}

if (require.main === module) {
  const read = file => JSON.parse(fs.readFileSync(file, 'utf8'));
  const project = read('src/project.json');
  const errors = routes(project, read('src/pages.json'));
  function walk(dir) {
    for (const item of fs.readdirSync(dir, { withFileTypes: true })) {
      const file = dir + '/' + item.name;
      if (item.isSymbolicLink()) errors.push(file + ' [M01] 源码不得为软链接');
      else if (item.isDirectory()) walk(file);
      else if (/\.(vue|[cm]?[jt]sx?)$/.test(file)) errors.push(...scan(file, fs.readFileSync(file, 'utf8'), project));
    }
  }
  walk('src');
  if (errors.length) {
    console.error(errors.join('\n'));
    process.exitCode = 1;
  } else console.log('移动端架构检查通过');
}
module.exports = { scan, routes };
