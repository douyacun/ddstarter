// 只解析源码，不执行项目模块。两个入口必须注册相同模块，词条使用扁平字符串。
const fs = require('node:fs');
const ts = require('typescript');
const han = /\p{Script=Han}/u;
const errors = [];
const parse = (path) => ts.createSourceFile(path, fs.readFileSync(path, 'utf8'), ts.ScriptTarget.Latest, true);
const slots = (text) => [...new Set(Array.from(text.matchAll(/\{\s*([\w.]+)\s*[,}]/g), (m) => m[1]))].sort().join(',');
function dictionary(lang) {
  const folder = 'src/locales/' + lang;
  const entry = parse(folder + '.ts');
  const imports = new Map(entry.statements.filter(ts.isImportDeclaration)
    .map((n) => [n.importClause?.name?.text, n.moduleSpecifier.text]));
  const modules = entry.statements.find(ts.isExportAssignment).expression.properties
    .map((n) => imports.get(n.expression.getText()));
  const messages = new Map();
  for (const file of fs.readdirSync(folder).filter((f) => f.endsWith('.ts'))) {
    const path = folder + '/' + file;
    if (!modules.includes('./' + lang + '/' + file.slice(0, -3))) errors.push(path + ' 未注册');
    const fields = parse(path).statements.find(ts.isExportAssignment).expression.properties;
    for (const field of fields) {
      const key = field.name?.text;
      const text = field.initializer?.text;
      if (!key || !ts.isStringLiteralLike(field.initializer) || !text.trim()) {
        errors.push(path + ' 需要非空字符串词条 ' + key);
        continue;
      }
      if (messages.has(key)) errors.push(path + ' 重复词条 ' + key);
      if (lang === 'en-US' && han.test(text)) errors.push(path + ' 英文词条残留中文 ' + key);
      messages.set(key, { file, params: slots(text) });
    }
  }
  return messages;
}
const zh = dictionary('zh-CN');
const en = dictionary('en-US');
for (const key of new Set([...zh.keys(), ...en.keys()])) {
  if (!zh.has(key) || !en.has(key)) errors.push((zh.has(key) ? 'en-US' : 'zh-CN') + ' 缺少 ' + key);
  else if (zh.get(key).file !== en.get(key).file || zh.get(key).params !== en.get(key).params)
    errors.push(key + ' 所属模块或占位符不一致');
}
function checkKey(key, where) {
  if (!zh.has(key)) errors.push(where + ' 未定义词条 ' + key);
}
// Umi 由嵌套路由生成菜单键，不能只查 formatMessage 调用。
function checkRoutes(routes, prefix) {
  for (const route of routes.elements) {
    const prop = (key) => route.properties.find((item) => item.name?.text === key)?.initializer;
    const name = prop('name')?.text;
    const id = name ? prefix + '.' + name : prefix;
    if (name) checkKey(id, 'config/routes.ts');
    if (prop('routes')) checkRoutes(prop('routes'), id);
  }
}
checkRoutes(parse('config/routes.ts').statements.find(ts.isExportAssignment).expression, 'menu');
for (const file of fs.readdirSync('src', { recursive: true })) {
  if (!/\.[jt]sx?$/.test(file) || /^(\.umi|gen[\\/]|locales[\\/])|\.(test|spec|d)\.[jt]sx?$/.test(file)) continue;
  const source = parse('src/' + file);
  function visit(n) {
    const where = () => file + ':' + (source.getLineAndCharacterOfPosition(n.getStart()).line + 1);
    if ((ts.isStringLiteralLike(n) || ts.isJsxText(n) || ts.isTemplateLiteralToken(n)) && han.test(n.text)) {
      // 旧版服务端附件名属于协议值，不是前端展示文案。
      if (!(file.replaceAll('\\', '/') === 'pages/Assistant/surface.ts' && n.text === '回复.txt'))
        errors.push(where() + ' 中文硬编码 ' + n.text.trim().slice(0, 36));
    }
    if (ts.isCallExpression(n)) {
      const name = n.expression.name?.text || n.expression.text;
      const arg = n.arguments[0];
      if (name === 'formatMessage' && arg && ts.isObjectLiteralExpression(arg)) {
        const id = arg.properties.find((p) => p.name?.text === 'id')?.initializer;
        if (id && ts.isStringLiteralLike(id)) checkKey(id.text, where());
      }
      if (arg && ts.isStringLiteralLike(arg) && (name === 'msg' || name === 't')) {
        const key = name === 't' && /Appearance\.tsx|login[\\/]index\.tsx/.test(file) ? 'pages.login.' + arg.text : arg.text;
        checkKey(key, where());
        if (name === 'msg' && zh.has(key)) {
          const values = n.arguments[1];
          const args = values && ts.isObjectLiteralExpression(values)
            ? values.properties.map((p) => p.name?.text).sort().join(',') : '';
          if (args !== zh.get(key).params) errors.push(where() + ' 调用参数与词条不一致 ' + key);
        }
      }
    }
    ts.forEachChild(n, visit);
  }
  visit(source);
}
if (errors.length) {
  console.error(errors.join('\n'));
  process.exitCode = 1;
} else console.log('中英文语言包检查通过，共 ' + zh.size + ' 对词条');
