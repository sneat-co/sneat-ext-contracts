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

// The projects a plan releases, from its front matter (`project: patch`).
export const plannedProjects = (plan) => {
  const frontMatter = /^---\r?\n([\s\S]*?)\r?\n---/.exec(plan)?.[1] ?? '';
  return [...frontMatter.matchAll(/^['"]?([^'":\s]+)['"]?\s*:\s*['"]?(\w+)/gm)]
    .filter(([, , bump]) => bump !== 'none')
    .map(([, project]) => project);
};

const versionOf = (source) => /const Version = "([^"]+)"/.exec(source ?? '')?.[1];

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
  const planned = new Set(
    tree
      .filter((file) => /^\.nx\/version-plans\/[^/]+\.md$/.test(file))
      .flatMap((file) => plannedProjects(repo.headText(file))),
  );
  const problems = [];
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
            `Run: pnpm nx release plan patch --projects=${project} --message "<what changed>"`,
        );
      }
      continue;
    }
    const versionFile = `${family}/version.go`;
    const version = versionOf(repo.headText(versionFile));
    if (version === undefined) {
      problems.push(`${family}: no libs/${family}/project.json and no Version in ${versionFile}, so nothing can release it.`);
    } else if (repo.tagExists(`${family}/v${version}`)) {
      problems.push(
        `${family}: ${changed.join(', ')} changed, but ${family}/v${version} is already tagged. Raise Version in ${versionFile}.`,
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
  for (const problem of problems) console.error(`::error title=Go change without a release::${problem}`);
  if (problems.length > 0) process.exit(1);
  console.log('Every Go contract change in this pull request has a release.');
}
