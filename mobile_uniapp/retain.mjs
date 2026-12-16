// 两个平台的编译器共享 app 输出位置。成功之后各自保留一份，防止后一次编译覆盖前一次。
import { cpSync, rmSync } from 'node:fs';
const platform = process.argv[2];
if (!['android', 'ios'].includes(platform)) throw Error('移动平台无效');
const target = 'dist/build/app-' + platform;
rmSync(target, { recursive: true, force: true });
cpSync('dist/build/app', target, { recursive: true });
