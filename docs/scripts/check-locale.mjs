#!/usr/bin/env node
// Checks a translation of the docs against English.
//
//   npm run docs:check -- root     English only: links and markdown
//   npm run docs:check -- zh-tw    one locale
//   npm run docs:check -- --all    every planned locale; fails on any
//                                  locale not translated yet
//
// For a locale it checks that:
//   - docs/<code>/guide/ holds the same files as docs/guide/;
//   - readmes/README.<code>.md exists;
//   - each page has as many headings of each level as English, and the same
//     code fences with the same contents (code is never translated);
//   - every relative link resolves to a file in the same locale;
//   - no literal "**" is left in the rendered HTML (broken bold);
//   - docs/.vitepress/locales/<code>.ts satisfies LocaleStrings (tsc).
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import MarkdownIt from 'markdown-it';

const DOCS = dirname(dirname(fileURLToPath(import.meta.url)));
const ROOT = dirname(DOCS);
const LOCALES = ['zh-tw', 'zh-cn', 'ja', 'ko', 'fr', 'de', 'es', 'pt', 'it', 'ru', 'tr', 'vi', 'id', 'ar'];

const md = new MarkdownIt({ html: true });

const args = process.argv.slice(2);
if (args.length === 0) {
  console.error('usage: npm run docs:check -- <root|code|--all>');
  console.error(`codes: ${LOCALES.join(', ')}`);
  process.exit(2);
}
const all = args.includes('--all');
const targets = all ? ['root', ...LOCALES] : args;

let failed = false;
for (const code of targets) {
  if (code !== 'root' && !LOCALES.includes(code)) {
    console.error(`${code}: unknown locale (one of: root, ${LOCALES.join(', ')})`);
    failed = true;
    continue;
  }
  const problems = check(code);
  if (problems === null) {
    console.log(`${code}: not translated yet`);
    if (all) failed = true;
    continue;
  }
  if (problems.length === 0) {
    console.log(`${code}: ok`);
  } else {
    failed = true;
    console.log(`${code}: ${problems.length} problem(s)`);
    for (const p of problems) console.log(`  - ${p}`);
  }
}
process.exit(failed ? 1 : 0);

/** The problems of one locale, or null when it has not been started. */
function check(code) {
  const problems = [];
  const enGuide = join(DOCS, 'guide');
  const enPages = markdownFiles(enGuide);

  if (code === 'root') {
    for (const file of [join(DOCS, 'index.md'), ...enPages.map((f) => join(enGuide, f))]) {
      problems.push(...checkLinks(file, DOCS), ...checkRendered(file));
    }
    return problems;
  }

  const localeDir = join(DOCS, code);
  const guide = join(localeDir, 'guide');
  const localeFile = join(DOCS, '.vitepress', 'locales', `${code}.ts`);
  const readme = join(ROOT, 'readmes', `README.${code}.md`);
  if (!existsSync(guide) && !existsSync(localeFile) && !existsSync(readme)) {
    return null;
  }

  // The file set.
  const pages = existsSync(guide) ? markdownFiles(guide) : [];
  for (const f of enPages) if (!pages.includes(f)) problems.push(`missing ${code}/guide/${f}`);
  for (const f of pages) if (!enPages.includes(f)) problems.push(`extra ${code}/guide/${f} (not in English)`);
  if (!existsSync(join(localeDir, 'index.md'))) problems.push(`missing ${code}/index.md`);
  if (!existsSync(readme)) problems.push(`missing readmes/README.${code}.md`);

  // Structure and code of each page.
  for (const f of pages.filter((p) => enPages.includes(p))) {
    const en = readFileSync(join(enGuide, f), 'utf8');
    const tr = readFileSync(join(guide, f), 'utf8');
    problems.push(...compareStructure(`${code}/guide/${f}`, en, tr));
  }
  if (existsSync(join(localeDir, 'index.md'))) {
    problems.push(
      ...compareStructure(`${code}/index.md`, readFileSync(join(DOCS, 'index.md'), 'utf8'), readFileSync(join(localeDir, 'index.md'), 'utf8')),
    );
  }
  if (existsSync(readme)) {
    problems.push(...compareStructure(`readmes/README.${code}.md`, readFileSync(join(ROOT, 'README.md'), 'utf8'), readFileSync(readme, 'utf8')));
  }

  // Links and rendering.
  const files = pages.map((f) => join(guide, f));
  if (existsSync(join(localeDir, 'index.md'))) files.push(join(localeDir, 'index.md'));
  for (const file of files) {
    problems.push(...checkLinks(file, localeDir), ...checkRendered(file));
  }

  // The locale file.
  if (!existsSync(localeFile)) {
    problems.push(`missing .vitepress/locales/${code}.ts`);
  } else {
    problems.push(...typeCheck(localeFile));
  }
  return problems;
}

function markdownFiles(dir) {
  return readdirSync(dir).filter((f) => f.endsWith('.md')).sort();
}

/** Headings by level and fenced code blocks, from markdown-it's tokens. */
function structure(source) {
  const headings = {};
  const fences = [];
  for (const token of md.parse(source, {})) {
    if (token.type === 'heading_open') headings[token.tag] = (headings[token.tag] ?? 0) + 1;
    if (token.type === 'fence') fences.push({ info: token.info.trim(), content: token.content, line: (token.map?.[0] ?? 0) + 1 });
  }
  return { headings, fences };
}

function compareStructure(name, en, tr) {
  const problems = [];
  const a = structure(en);
  const b = structure(tr);
  for (const level of new Set([...Object.keys(a.headings), ...Object.keys(b.headings)])) {
    const want = a.headings[level] ?? 0;
    const got = b.headings[level] ?? 0;
    if (want !== got) problems.push(`${name}: ${got} ${level} heading(s), English has ${want}`);
  }
  if (a.fences.length !== b.fences.length) {
    problems.push(`${name}: ${b.fences.length} code block(s), English has ${a.fences.length}`);
  } else {
    a.fences.forEach((fence, i) => {
      const other = b.fences[i];
      if (fence.info !== other.info || fence.content !== other.content) {
        problems.push(`${name}:${other.line}: code block ${i + 1} differs from English (code is not translated)`);
      }
    });
  }
  return problems;
}

/** Relative links (and images) must resolve to a file within `localeDir`. */
function checkLinks(file, localeDir) {
  const problems = [];
  const name = relative(DOCS, file);
  const source = readFileSync(file, 'utf8');
  const hrefs = [];
  const walk = (tokens) => {
    for (const token of tokens) {
      if (token.type === 'link_open') hrefs.push(token.attrGet('href'));
      if (token.type === 'image') hrefs.push(token.attrGet('src'));
      if (token.children) walk(token.children);
    }
  };
  walk(md.parse(source, {}));
  for (const href of hrefs) {
    if (!href || /^[a-z][a-z0-9+.-]*:/i.test(href) || href.startsWith('#') || href.startsWith('/')) continue;
    const path = decodeURIComponent(href.split('#')[0]);
    if (path === '') continue;
    const target = resolve(dirname(file), path);
    if (!existsSync(target)) {
      problems.push(`${name}: link to ${href} does not resolve`);
      continue;
    }
    // Images and the repository's own files (README, PORTING, ...) are
    // shared; a page link must stay in the same locale.
    const inDocs = !relative(DOCS, target).startsWith('..');
    const shared = !inDocs || relative(DOCS, target).startsWith('images');
    if (!shared && relative(localeDir, target).startsWith('..')) {
      problems.push(`${name}: link to ${href} leaves the locale`);
    }
    if (!shared && localeDir === DOCS && LOCALES.some((c) => relative(join(DOCS, c), target).split('/')[0] !== '..')) {
      problems.push(`${name}: link to ${href} points into a translation`);
    }
  }
  return problems;
}

/** A literal "**" in the HTML means bold markup that did not render. */
function checkRendered(file) {
  const problems = [];
  const name = relative(DOCS, file);
  const html = md.render(readFileSync(file, 'utf8'));
  // Code is allowed to hold "**" (a Go pointer to a pointer, a glob).
  const text = html.replace(/<pre[\s\S]*?<\/pre>/g, '').replace(/<code>[\s\S]*?<\/code>/g, '');
  const at = text.indexOf('**');
  if (at !== -1) {
    const snippet = text.slice(Math.max(0, at - 30), at + 30).replace(/\s+/g, ' ');
    problems.push(`${name}: literal "**" in the rendered page near "${snippet}"`);
  }
  return problems;
}

/** tsc on a file that requires the locale to satisfy LocaleStrings. */
function typeCheck(localeFile) {
  const dir = mkdtempSync(join(tmpdir(), 'shieldon-locale-'));
  try {
    const probe = join(dir, 'probe.ts');
    const rel = (p) => relative(dir, p).replace(/\.ts$/, '').replace(/\\/g, '/');
    writeFileSync(
      probe,
      `import type { LocaleStrings } from '${rel(join(DOCS, '.vitepress/locales/types.ts'))}';\n` +
        `import locale from '${rel(localeFile)}';\n` +
        `const checked: LocaleStrings = locale;\nvoid checked;\n`,
    );
    const tsc = join(DOCS, 'node_modules', 'typescript', 'bin', 'tsc');
    const run = spawnSync(
      process.execPath,
      [tsc, '--noEmit', '--strict', '--target', 'es2022', '--module', 'esnext', '--moduleResolution', 'bundler', '--skipLibCheck', probe, localeFile],
      { encoding: 'utf8' },
    );
    if (run.status === 0) return [];
    const out = `${run.stdout}${run.stderr}`.trim().split('\n').filter(Boolean);
    return [`.vitepress/locales/${relative(join(DOCS, '.vitepress/locales'), localeFile)} does not satisfy LocaleStrings:`, ...out.map((l) => `    ${l}`)];
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
