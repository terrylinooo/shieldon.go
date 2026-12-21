import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig, type DefaultTheme, type HeadConfig, type LocaleConfig } from 'vitepress';
import type { LocaleStrings, PageSlug, SidebarGroup } from './locales/types';

// Everything shared by the locales lives here; each locale's strings live
// in locales/<code>.ts (root.ts for English). A locale is on once its file
// exists; its pages are docs/<code>/index.md and docs/<code>/guide/*.md.

const SITE = 'https://terrylinooo.github.io/shieldon.go/';
const BASE = '/shieldon.go/';
const REPO = 'https://github.com/terrylinooo/shieldon.go';
const DOCS = dirname(dirname(fileURLToPath(import.meta.url)));
const ROOT = dirname(DOCS);

/** Every locale the site is planned for, in language-menu order. */
export const LOCALE_CODES = [
  'root', 'zh-tw', 'zh-cn', 'ja', 'ko', 'fr', 'de', 'es', 'pt', 'it', 'ru', 'tr', 'vi', 'id', 'ar',
] as const;

/** The version and the Go version, from the module's own metadata. */
const VERSION = /const Version = "([^"]+)"/.exec(readFileSync(join(ROOT, 'version.go'), 'utf8'))?.[1] ?? '';
const GO_VERSION = /^go (\d+\.\d+)/m.exec(readFileSync(join(ROOT, 'go.mod'), 'utf8'))?.[1] ?? '';

/** The sidebar: the groups and their pages, in order. */
const SIDEBAR: [SidebarGroup, PageSlug[]][] = [
  ['gettingStarted', ['README', 'installation', 'how-it-works', 'configuration', 'middleware', 'frameworks']],
  ['protection', ['rule-components', 'honeypot', 'scanner-probes', 'cross-site-bans', 'javascript-cookie', 'captcha']],
  ['operations', ['alerts', 'edge-firewalls', 'storage', 'several-servers', 'known-limitations']],
  ['beyond', ['extending', 'without-middleware']],
];

// Locale files that exist. esbuild bundles every file the template
// literal can name, so the import below finds each one.
const available = new Set(readdirSync(join(DOCS, '.vitepress/locales')).map((f) => f.replace(/\.ts$/, '')));
const codes = LOCALE_CODES.filter((code) => available.has(code));
const strings: Record<string, LocaleStrings> = {};
for (const code of codes) {
  strings[code] = (await import(`./locales/${code}.ts`)).default as LocaleStrings;
}

const prefix = (code: string) => (code === 'root' ? '/' : `/${code}/`);
const pageLink = (code: string, slug: PageSlug) => `${prefix(code)}guide/${slug === 'README' ? '' : slug}`;

function themeConfig(code: string): DefaultTheme.Config {
  const t = strings[code].themeConfig;
  return {
    nav: [
      { text: t.nav.gettingStarted, link: pageLink(code, 'installation') },
      { text: t.nav.protection, link: pageLink(code, 'rule-components') },
      { text: t.nav.operations, link: pageLink(code, 'edge-firewalls') },
      { text: t.nav.apiReference, link: 'https://pkg.go.dev/github.com/terrylinooo/shieldon.go' },
      {
        text: `v${VERSION}`,
        items: [
          { text: t.nav.docsIndex, link: pageLink(code, 'README') },
          { text: t.nav.changelog, link: `${REPO}/blob/main/CHANGELOG.md` },
          { text: t.nav.porting, link: `${REPO}/blob/main/PORTING.md` },
          { text: t.nav.phpVersion, link: 'https://terrylinooo.github.io/shieldon/' },
        ],
      },
    ],
    sidebar: {
      [`${prefix(code)}guide/`]: SIDEBAR.map(([group, pages], i) => ({
        text: t.sidebar.groups[group],
        collapsed: i === 0 ? false : true,
        items: pages.map((slug) => ({ text: t.sidebar.pages[slug], link: pageLink(code, slug) })),
      })),
    },
    editLink: { pattern: `${REPO}/edit/main/docs/:path`, text: t.editLink },
    footer: t.footer,
    outline: { label: t.outline },
    docFooter: t.docFooter,
    lastUpdated: { text: t.lastUpdated },
    returnToTopLabel: t.returnToTop,
    sidebarMenuLabel: t.sidebarMenuLabel,
    darkModeSwitchLabel: t.darkModeSwitchLabel,
    lightModeSwitchTitle: t.lightModeSwitchTitle,
    darkModeSwitchTitle: t.darkModeSwitchTitle,
    langMenuLabel: t.langMenuLabel,
    skipToContentLabel: t.skipToContent,
    notFound: { title: t.notFound.title, quote: t.notFound.quote, linkLabel: t.notFound.linkLabel, linkText: t.notFound.linkText },
  };
}

const locales: LocaleConfig<DefaultTheme.Config> = {};
const rewrites: Record<string, string> = {};
const searchLocales: Record<string, unknown> = {};
for (const code of codes) {
  const s = strings[code];
  locales[code] = {
    label: s.label,
    lang: s.lang,
    dir: s.dir ?? 'ltr',
    description: s.description,
    ...(code === 'root' ? {} : { link: prefix(code) }),
    themeConfig: themeConfig(code),
  };
  const dir = code === 'root' ? '' : `${code}/`;
  rewrites[`${dir}guide/README.md`] = `${dir}guide/index.md`;
  const q = s.themeConfig.search;
  searchLocales[code] = {
    translations: {
      button: { buttonText: q.buttonText, buttonAriaLabel: q.buttonAriaLabel },
      modal: {
        displayDetails: q.displayDetails,
        resetButtonTitle: q.resetButtonTitle,
        backButtonTitle: q.backButtonTitle,
        noResultsText: q.noResultsText,
        footer: { selectText: q.selectText, navigateText: q.navigateText, closeText: q.closeText },
      },
    },
  };
}

/** The locale a source path belongs to, and the path within it. */
function splitLocale(filePath: string): [string, string] {
  const first = filePath.split('/')[0];
  return codes.includes(first as (typeof codes)[number]) && first !== 'root'
    ? [first, filePath.slice(first.length + 1)]
    : ['root', filePath];
}

/** The URL of a source path within a locale, as the build writes it. */
function pageUrl(code: string, path: string): string {
  const rel = path
    .replace(/(^|\/)README\.md$/, '$1')
    .replace(/(^|\/)index\.md$/, '$1')
    .replace(/\.md$/, '.html');
  return `${SITE}${code === 'root' ? '' : `${code}/`}${rel}`;
}

/** Links to the repository's files from the docs, as GitHub URLs. */
const REPO_FILE = /^(?:\.\.\/)+(README|PORTING|CHANGELOG|LICENSE)(\.md)?(#.*)?$/;
const README_LOCALE = /^(?:\.\.\/)+readmes\/(README\.[a-z-]+\.md)(#.*)?$/;

export default defineConfig({
  base: process.env.VITEPRESS_BASE ?? BASE,
  appearance: 'dark',
  title: 'Shieldon for Go',
  description: strings.root.description,
  cleanUrls: false,
  lastUpdated: false,
  srcExclude: ['scripts/**', 'package.json', 'package-lock.json'],
  rewrites,
  ignoreDeadLinks: [REPO_FILE, README_LOCALE],
  markdown: {
    config(md) {
      md.core.ruler.after('inline', 'rewrite-doc-links', (state) => {
        for (const token of state.tokens) {
          if (token.type !== 'inline' || !token.children) continue;
          for (const child of token.children) {
            if (child.type !== 'link_open') continue;
            const href = child.attrGet('href');
            if (!href) continue;
            let m: RegExpExecArray | null;
            if (/^(\.\/)?README\.md(#.*)?$/.test(href)) {
              child.attrSet('href', href.replace(/^(\.\/)?README\.md/, './index.md'));
            } else if ((m = REPO_FILE.exec(href))) {
              const file = m[1] === 'LICENSE' ? 'LICENSE' : `${m[1]}.md`;
              child.attrSet('href', m[1] === 'README' ? `${REPO}#readme` : `${REPO}/blob/main/${file}${m[3] ?? ''}`);
            } else if ((m = README_LOCALE.exec(href))) {
              child.attrSet('href', `${REPO}/blob/main/readmes/${m[1]}${m[2] ?? ''}`);
            }
          }
        }
      });
    },
  },
  sitemap: {
    hostname: SITE,
  },
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: `${BASE}logo.svg` }],
    ['meta', { name: 'theme-color', content: '#0f3d33' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:site_name', content: 'Shieldon for Go' }],
    ['meta', { property: 'og:image', content: `${SITE}og-card.png` }],
    ['meta', { property: 'og:image:width', content: '1200' }],
    ['meta', { property: 'og:image:height', content: '630' }],
    ['meta', { property: 'og:image:alt', content: `Shieldon for Go v${VERSION} — Application-Layer WAF for Go` }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
    ['meta', { name: 'twitter:creator', content: '@terrylinooo' }],
    ['meta', { name: 'twitter:image', content: `${SITE}og-card.png` }],
  ],
  transformPageData(pageData) {
    // The home page of each locale takes its title and description from
    // the locale file, so docs/<code>/index.md is the same in every locale.
    const [code, path] = splitLocale(pageData.filePath);
    if (path === 'index.md') {
      pageData.title = strings[code].homeTitle;
      pageData.description = strings[code].homeDescription;
    }
  },
  transformHead({ pageData, title, description }) {
    const [code, path] = splitLocale(pageData.filePath);
    const url = pageUrl(code, path);
    const head: HeadConfig[] = [
      ['link', { rel: 'canonical', href: url }],
      ['meta', { property: 'og:url', content: url }],
      ['meta', { property: 'og:title', content: title }],
      ['meta', { property: 'og:description', content: description }],
      ['meta', { property: 'og:locale', content: strings[code].lang.replace('-', '_') }],
      ['meta', { name: 'twitter:title', content: title }],
      ['meta', { name: 'twitter:description', content: description }],
    ];
    if (pageData.isNotFound) return head;
    // hreflang: every locale that has this page, and English as the default.
    for (const other of codes) {
      const file = join(DOCS, other === 'root' ? '' : other, path);
      if (!existsSync(file)) continue;
      head.push(['link', { rel: 'alternate', hreflang: strings[other].lang, href: pageUrl(other, path) }]);
      if (other === 'root') {
        head.push(['link', { rel: 'alternate', hreflang: 'x-default', href: pageUrl(other, path) }]);
      }
    }
    return head;
  },
  locales,
  themeConfig: {
    logo: '/logo.svg',
    siteTitle: false,
    search: {
      provider: 'local',
      options: { locales: searchLocales },
    },
    socialLinks: [
      { icon: 'github', link: REPO },
      { icon: 'x', link: 'https://x.com/terrylinooo' },
    ],
    // Read by ShieldonHome.vue.
    shieldon: { version: VERSION, go: GO_VERSION },
  } as DefaultTheme.Config & { shieldon: { version: string; go: string } },
});
