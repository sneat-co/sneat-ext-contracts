#!/usr/bin/env node
// Go version-plan guard: a pull request that changes what a family's Go module
// ships must also say how it is released.
//
// `nx release plan:check` sees only Nx projects, so libs/<family>/**. A Go half
// lives in <family>/** and is tagged from the same plan, or, when the family
// has no npm package, from <family>/version.go. A change there without either
// merged green and released nothing: contactus af2b769 (2026-09-17) and four
// contactus changes on 2026-11-02. See backstage lesson
// a-successful-release-run-must-not-hide-a-noop-publication.
//
// Usage: node tools/go-version-plan/check.mjs <base> <head>

import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';

import { parseVersionPlan } from '../release-candidate/release-candidate.mjs';

const siblingModule = 'github.com/sneat-co/sneat-ext-contracts/';

// Compiled into consumers: not a test, not a fixture.
export const isShippedGo = (file) =>
  file.endsWith('.go') && !file.endsWith('_test.go') && !file.split('/').includes('testdata');

// The versions of this repo's own modules that a go.mod asks for. Consumers
// resolve these from tags, so a wrong one breaks them until the fix is tagged.
// Other requirements are left out on purpose: a consumer may raise those itself.
export const siblingRequirements = (goMod) =>
  goMod
    .split('\n')
    .map((line) => line.replace(/\/\/.*/, '').replace(/^\s*require\s/, '').trim())
    .filter((line) => line.startsWith(siblingModule))
    .sort()
    .join('\n');

const versionOf = (source) => /const Version = "([^"]+)"/.exec(source ?? '')?.[1];

// Go reads only a plain x.y.z tag as a normal release.
const isPlain = (version) => /^\d+\.\d+\.\d+$/.test(version);

const isHigher = (version, than) => {
  const [a, b] = [version, than].map((v) => v.split('.').map(Number));
  const index = a.findIndex((part, i) => part !== b[i]);
  return index >= 0 && a[index] > b[index];
};

/**
 * @param {{ files(): string[], tree(): string[], baseText(p: string): string|undefined,
 *   headText(p: string): string|undefined, tagExists(t: string): boolean }} repo
 * @returns {string[]} one message for each family whose change would not be released
 */
export function findUnplannedGoChanges(repo) {
  const tree = repo.tree();
  const files = repo.files();
  const families = tree
    .map((file) => /^([^/]+)\/go\.mod$/.exec(file)?.[1])
    .filter((family) => family !== undefined);
  const planned = new Set();
  const problems = [];
  // The release tool's own parser: a plan it rejects would pass here, merge,
  // and then stop every release until someone edits it.
  for (const file of tree.filter((path) => /^\.nx\/version-plans\/[^/]+\.md$/.test(path))) {
    try {
      for (const [project] of parseVersionPlan(repo.headText(file), file)) planned.add(project);
    } catch (error) {
      problems.push(error.message);
    }
  }
  for (const family of families) {
    const goMod = `${family}/go.mod`;
    const changed = files.filter(
      (file) =>
        file.startsWith(`${family}/`) &&
        (isShippedGo(file) ||
          (file === goMod &&
            siblingRequirements(repo.baseText(goMod) ?? '') !== siblingRequirements(repo.headText(goMod)))),
    );
    if (changed.length === 0) continue;

    const manifest = repo.headText(`libs/${family}/project.json`);
    if (manifest !== undefined) {
      const project = JSON.parse(manifest).name;
      if (!planned.has(project)) {
        problems.push(
          `${family}: ${changed.join(', ')} changed, but no version plan releases ${project}. ` +
            // Nx sees no change under libs/, so without the flag it writes no plan.
            `Run: pnpm nx release plan patch --only-touched=false --projects=${project} --message "<what changed>"`,
        );
      }
      continue;
    }
    const versionFile = `${family}/version.go`;
    const version = versionOf(repo.headText(versionFile));
    if (version === undefined) {
      problems.push(`${family}: no libs/${family}/project.json and no Version in ${versionFile}, so nothing can release it.`);
      continue;
    }
    if (!isPlain(version)) {
      problems.push(`${family}: Version ${version} in ${versionFile} is not a plain x.y.z version, so Go would not use its tag.`);
      continue;
    }
    // Compared with the base too: its version may be merged but not tagged yet,
    // and a lower one would be tagged without becoming the latest.
    const released = versionOf(repo.baseText(versionFile));
    if (repo.tagExists(`${family}/v${version}`) || (released !== undefined && isPlain(released) && !isHigher(version, released))) {
      problems.push(
        `${family}: ${changed.join(', ')} changed, but ${versionFile} has Version ${version}` +
          `${released === undefined ? '' : `, and the base has ${released}`}. Raise it to a version that is not tagged.`,
      );
    }
  }
  return problems;
}

export function gitRepository(base, head, cwd) {
  const git = (...args) => execFileSync('git', args, { cwd, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  const lines = (output) => output.split('\0').filter(Boolean);
  // A path that is absent from the revision is an answer; any other failure throws.
  const text = (revision, file) =>
    git('ls-tree', '-z', '--name-only', revision, '--', file) === '' ? undefined : git('show', `${revision}:${file}`);
  return {
    // --no-renames: a file moved between families changes both of them.
    files: () => lines(git('diff', '-z', '--no-renames', '--name-only', base, head)),
    tree: () => lines(git('ls-tree', '-r', '-z', '--name-only', head)),
    baseText: (file) => text(base, file),
    headText: (file) => text(head, file),
    tagExists: (tag) => git('tag', '--list', tag).trim() === tag,
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const [base, head] = process.argv.slice(2);
  if (!base || !head) {
    console.error('usage: check.mjs <base> <head>');
    process.exit(2);
  }
  const problems = findUnplannedGoChanges(gitRepository(base, head, process.cwd()));
  for (const problem of problems) console.error(`::error title=Go version plan::${problem}`);
  if (problems.length > 0) process.exit(1);
  console.log('Every Go contract change in this pull request has a release.');
}
