// Node 24 直接运行。三个独立工程用相同样例验证二进制、JSON 和异常降级。
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import test from 'node:test';

const raw = readFileSync(
  new URL('../agent_go/internal/app/testdata/member-text-v0.9.jsonl', import.meta.url),
  'utf8'
)
  .trim()
  .split('\n');
for (const dir of ['web_nextjs/components', 'desktop_tauri/src', 'mobile_uniapp/src/assistant']) {
  const { capability, cursor, readSurface } = await import('../' + dir + '/memberSurface.ts');
  test(dir, () => {
    const run = {
      runId: 'demo',
      text: '甲😊\n乙',
      state: 'completed',
      sequence: '7',
      ui: capability,
    };
    assert.equal(cursor(run), 3);
    for (const patch of [
      { ui: null },
      { sequence: '9007199254740993' },
      { state: 'cancelled' },
      { ui: { ...capability, catalogId: 'urn:ddstarter:admin:roles:1' } },
    ]) {
      assert.equal(cursor({ ...run, ...patch }), undefined);
    }
    const page = (lines = raw) => [
      ...lines.map((s, i) => ({
        runId: 'demo',
        sequence: String(i + 4),
        ui: { toolName: 'member_text', payload: Buffer.from(s).toString('base64') },
      })),
      { runId: 'demo', sequence: '7', snapshot: run },
    ];
    const read = (events) => readSurface(run, events, (v) => Buffer.from(v, 'base64').toString());
    assert.deepEqual(read(page()), { characters: 4, lines: 2 });
    const binary = page();
    for (const e of binary) {
      e.sequence = BigInt(e.sequence);
      if (e.ui) e.ui.payload = Buffer.from(e.ui.payload, 'base64');
    }
    assert.deepEqual(read(binary), { characters: 4, lines: 2 });
    for (const [before, after] of [
      ['TextResult', 'RoleResult'],
      ['"root"', '"root","action":"commit"'],
      ['"lines":2', '"lines":3'],
      ['/result', '/file'],
      ['demo-member_text', 'other'],
      [capability.catalogId, 'https://example.invalid'],
    ]) {
      assert.equal(read(page(raw.map((x) => x.replace(before, after)))), undefined);
    }
    for (const patch of [
      { runId: 'foreign' },
      { sequence: '6' },
      { ui: { toolName: 'read_role' } },
      { ui: { toolName: 'member_text', payload: 'invalid' } },
    ]) {
      const events = page();
      Object.assign(events[0], patch);
      assert.equal(read(events), undefined);
    }
    assert.equal(read(page().slice(1)), undefined);
    const stale = page();
    stale[3].snapshot = { ...run, text: '旧内容' };
    assert.equal(read(stale), undefined);
  });
}
