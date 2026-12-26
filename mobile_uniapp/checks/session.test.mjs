// 用真实适配器和内存中的 uni 替身模拟网络。禁止加载本机环境变量或访问真实后端。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { build } from 'vite';

test('换号丢弃迟到结果，旧拒绝响应不得注销新账号', async (t) => {
  const [{ output }] = await build({
    configFile: false, envFile: false, logLevel: 'silent',
    define: { 'import.meta.env.VITE_API_URL': JSON.stringify('https://example.invalid') },
    build: { write: false, lib: { entry: 'src/platform/api.ts', formats: ['es'] } },
  });
  const api = await import('data:text/javascript;base64,' + Buffer.from(output[0].code).toString('base64'));
  let resolve, request;
  globalThis.uni = {
    getLocale: () => 'zh-CN',
    request: options => { request = options; return new Promise(done => { resolve = done; }); },
  };
  t.after(() => { delete globalThis.uni; });
  const profile = 'member.v1.MemberService/GetProfile';
  const events = 'agent.v1.AgentService/ListEvents';
  const ok = { statusCode: 200, data: { baseResp: { code: '200' } } };
  for (const response of [ok, { statusCode: 401 }]) {
    api.changeSession('first');
    const before = api.call(profile, {});
    api.changeSession('second');
    const generation = api.epoch();
    resolve(response);
    await assert.rejects(before);
    assert.equal(api.epoch(), generation);
    assert.equal(api.loggedIn(), true);
  }
  const current = api.call(profile, {});
  assert.equal(request.url, 'https://example.invalid/api/' + profile);
  assert.equal(request.header.Authorization, 'Bearer second');
  const data = { ...ok.data, profile: { name: 'second' } };
  resolve({ statusCode: 200, data });
  assert.deepEqual(await current, data);
  const id = '9007199254740993';
  const pending = api.call(events, { afterSequence: id });
  assert.equal(request.url, 'https://example.invalid/api/member/' + events);
  assert.equal(request.header.Authorization, 'Bearer second');
  assert.equal(JSON.parse(request.data).afterSequence, id);
  resolve({ statusCode: 403 });
  await assert.rejects(pending);
  assert.equal(api.loggedIn(), false);
  const invalid = api.call(profile, {});
  assert.equal(request.header.Authorization, undefined);
  resolve({ statusCode: 200, data: {} });
  await assert.rejects(invalid);
});
