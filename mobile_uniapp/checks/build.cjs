// 只编译项目实际选择的平台。Android 与 iOS 共享中间目录，必须串行构建。
const { execFileSync } = require('node:child_process');
const { platforms } = require('../src/project.json');
if (!Array.isArray(platforms) || !platforms.length || new Set(platforms).size !== platforms.length ||
    platforms.some(p => !['weixin', 'android', 'ios'].includes(p))) {
  throw Error('请检查 src/project.json 的平台声明');
}
for (const platform of platforms) {
  execFileSync(process.execPath, [process.env.npm_execpath, 'run', 'build:' + platform], { stdio: 'inherit' });
}
