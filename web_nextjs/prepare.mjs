// 静态导出不能带入会员路由。只清理由本脚本创建并标记的目录，避免删除业务源码。
import { readFile, cp, rm, lstat, mkdir, writeFile } from 'node:fs/promises';
const { member, agent } = JSON.parse(await readFile('project.json', 'utf8'));
if (agent && !member) throw Error('助手需要会员服务');
const dest = 'app/(generated)',
  marker = dest + '/.ddstarter';
const stat = await lstat(dest).catch((err) => {
  if (err.code !== 'ENOENT') throw err;
});
if (stat) {
  if (!stat.isDirectory() || (await readFile(marker, 'utf8').catch(() => '')) !== 'generated')
    throw Error('路由目录未由模板管理，请先核对 ' + dest);
  await rm(dest, { recursive: true });
}
if (member) {
  await mkdir(dest);
  await writeFile(marker, 'generated');
  await cp('workspace', dest, { recursive: true });
}
