// 直接检查产物原始字节。最终平台上传校验独立进行。
import fs from 'node:fs';
import path from 'node:path';
const dir = 'dist/build/mp-weixin';
const packages = JSON.parse(fs.readFileSync(path.join(dir, 'app.json'))).subPackages || [];
const sizes = new Map(
  ['主包', ...packages.map((x) => x.root.replace(/\/$/, ''))].map((k) => [k, 0])
);
function count(folder) {
  for (const f of fs.readdirSync(folder, { withFileTypes: true })) {
    const p = path.join(folder, f.name);
    if (f.isDirectory()) count(p);
    else {
      const root = path.relative(dir, p).split(path.sep)[0],
        key = sizes.has(root) ? root : '主包';
      sizes.set(key, sizes.get(key) + fs.statSync(p).size);
    }
  }
}
count(dir);
for (const [name, size] of sizes) {
  console.log(name, size, 'bytes');
  if (size > 2 * 1024 * 1024) process.exitCode = 1;
}
