import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { isShippedGo, siblingRequirements } from './check.mjs';

const script = fileURLToPath(new URL('./check.mjs', import.meta.url));

const goMod = (media, core = 'v0.63.0') =>
  `module github.com/sneat-co/sneat-ext-contracts/contactus\n\nrequire (\n\tgithub.com/sneat-co/sneat-ext-contracts/media ${media}\n\tgithub.com/sneat-co/sneat-go-core ${core}\n)\n`;

const version = (v) => `package x\n\nconst Version = "${v}"\n`;

const baseline = {
  'contactus/go.mod': goMod('v0.1.0'),
  'contactus/contact.go': 'package contactus\n',
  'libs/contactus/project.json': '{"name":"contactus-contract"}',
  'libs/listus/project.json': '{"name":"listus-contract"}',
  'competios/go.mod': 'module github.com/sneat-co/sneat-ext-contracts/competios\n',
  'competios/version.go': version('0.1.0'),
  'chessraiders/go.mod': 'module github.com/sneat-co/sneat-ext-contracts/chessraiders\n',
  'chessraiders/version.go': version('0.9.0'),
};
const plan = (project, bump = 'patch') => ({ '.nx/version-plans/p.md': `---\n${project}: ${bump}\n---\n\nWhy.\n` });

// Runs the real command on two commits of a scratch repository.
function run(t, changes) {
  const cwd = mkdtempSync(path.join(tmpdir(), 'go-version-plan-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const git = (...args) => execFileSync('git', args, { cwd, encoding: 'utf8' });
  const commit = (files) => {
    for (const [file, content] of Object.entries(files)) {
      mkdirSync(path.dirname(path.join(cwd, file)), { recursive: true });
      if (content === null) rmSync(path.join(cwd, file));
      else writeFileSync(path.join(cwd, file), content);
    }
    git('add', '-A');
    git('-c', 'user.name=t', '-c', 'user.email=t@example.invalid', 'commit', '-q', '-m', 'x');
  };
  git('init', '-q');
  commit(baseline);
  git('tag', 'competios/v0.1.0');
  git('tag', 'old/v1.0.0');
  commit(changes);
  const result = spawnSync(process.execPath, [script, 'HEAD^', 'HEAD'], { cwd, encoding: 'utf8' });
  return { status: result.status, output: result.stdout + result.stderr };
}

const rejected = {
  'a shipped Go change without a plan (contactus, 2026-11-02)': [{ 'contactus/a/event.go': 'package a\n' }, /no version plan releases contactus-contract/],
  'a sibling requirement without a plan (contactus af2b769)': [{ 'contactus/go.mod': goMod('v0.1.1') }, /contactus\/go\.mod changed/],
  'a deleted Go file': [{ 'contactus/contact.go': null }, /contactus\/contact\.go changed/],
  'a plan for another project': [{ 'contactus/contact.go': 'package contactus // x\n', ...plan('listus-contract') }, /contactus-contract/],
  'a plan the release tool cannot read': [{ 'contactus/contact.go': 'package contactus // x\n', ...plan("'contactus-contract'") }, /unsupported version-plan field/],
  'a file moved to another family': [{ 'contactus/contact.go': null, 'competios/contact.go': 'package contactus\n', 'competios/version.go': version('0.2.0') }, /no version plan releases contactus-contract/],
  'a Go-only family at a tagged version': [{ 'competios/score.go': 'package competios\n' }, /Version 0\.1\.0, and the base has 0\.1\.0/],
  'a Go-only family at a lower version': [{ 'competios/score.go': 'package competios\n', 'competios/version.go': version('0.0.9') }, /Version 0\.0\.9, and the base has 0\.1\.0/],
  'a Go-only family whose version is merged but not tagged yet': [{ 'chessraiders/score.go': 'package chessraiders\n' }, /Version 0\.9\.0, and the base has 0\.9\.0/],
  'a prerelease version': [{ 'competios/score.go': 'package competios\n', 'competios/version.go': version('0.2.0-rc.1') }, /not a plain x\.y\.z version/],
  'a two-part version': [{ 'competios/score.go': 'package competios\n', 'competios/version.go': version('0.2') }, /not a plain x\.y\.z version/],
  'a new Go-only family at a tagged version': [{ 'old/go.mod': 'module x\n', 'old/version.go': version('1.0.0') }, /old\/version\.go has Version 1\.0\.0\. Raise it/],
  'a family nothing can release': [{ 'orphan/go.mod': 'module x\n', 'orphan/a.go': 'package orphan\n' }, /nothing can release it/],
};
for (const [name, [changes, message]] of Object.entries(rejected)) {
  test(`rejects ${name}`, (t) => {
    const { status, output } = run(t, changes);
    assert.equal(status, 1, output);
    assert.match(output, message);
  });
}

const accepted = {
  'a planned Go change': { 'contactus/contact.go': 'package contactus // x\n', ...plan('contactus-contract') },
  'a test-only change': { 'contactus/contact_test.go': 'package contactus\n', 'contactus/testdata/x.go': 'package x\n' },
  'a dependency update from another repository': { 'contactus/go.mod': goMod('v0.1.0', 'v0.91.14'), 'contactus/go.sum': 'x\n' },
  'a Go-only family with a raised version': { 'competios/score.go': 'package competios\n', 'competios/version.go': version('0.1.1') },
  'a version that is higher as a number, not as text': { 'chessraiders/score.go': 'package chessraiders\n', 'chessraiders/version.go': version('0.10.0') },
  'a new Go-only family': { 'fresh/go.mod': 'module x\n', 'fresh/version.go': version('0.1.0') },
  'a change outside every Go module': { 'README.md': 'x\n', 'libs/listus/src/index.ts': 'export {};\n' },
};
for (const [name, changes] of Object.entries(accepted)) {
  test(`accepts ${name}`, (t) => {
    const { status, output } = run(t, changes);
    assert.equal(status, 0, output);
  });
}

test('an unreadable revision fails instead of passing', (t) => {
  const cwd = mkdtempSync(path.join(tmpdir(), 'go-version-plan-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  execFileSync('git', ['init', '-q'], { cwd });
  assert.notEqual(spawnSync(process.execPath, [script, 'HEAD^', 'HEAD'], { cwd }).status, 0);
  assert.equal(spawnSync(process.execPath, [script], { cwd }).status, 2);
});

test('the printed command writes a plan although Nx sees no change', (t) => {
  assert.match(run(t, { 'contactus/contact.go': 'package contactus // x\n' }).output, /pnpm nx release plan patch --only-touched=false --projects=contactus-contract /);
});

test('parsers read the forms the repository uses', () => {
  assert.equal(siblingRequirements('require github.com/sneat-co/sneat-ext-contracts/media v0.1.0 // indirect\n'), 'github.com/sneat-co/sneat-ext-contracts/media v0.1.0');
  assert.ok(isShippedGo('a/b.go'));
  assert.ok(!isShippedGo('a/b_test.go'));
});

test('CI runs the guard on every pull request that plan:check covers', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/ci.yml', import.meta.url), 'utf8');
  const step = workflow.slice(workflow.indexOf('- name: Version plan check'), workflow.indexOf('- name: Tier-coherence check'));
  assert.match(step, /plan:check --base=HEAD\^1 --head=HEAD\n\s+node tools\/go-version-plan\/check\.mjs HEAD\^1 HEAD\n/);
  assert.match(workflow, /node --test tools\/go-version-plan\/check\.test\.mjs/);
});

test('release preparation proves it may open a pull request before it pushes the branch', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/prepare-release.yml', import.meta.url), 'utf8');
  const mint = workflow.indexOf('uses: actions/create-github-app-token@');
  const push = workflow.indexOf('git push --set-upstream origin "$branch"');
  assert.ok(mint > 0 && push > mint);
  const step = workflow.slice(mint, workflow.indexOf('- name:', mint));
  assert.match(step, /permission-contents: write\n/);
  assert.match(step, /permission-pull-requests: write\n/);
  assert.match(step, /permission-workflows: write\n/);
});
