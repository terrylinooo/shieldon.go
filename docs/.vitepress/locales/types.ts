/**
 * The schema every locale file (docs/.vitepress/locales/<code>.ts) must
 * satisfy. root.ts (English) is the reference. A translator copies
 * root.ts to <code>.ts and translates the strings; the file ends with
 * `satisfies LocaleStrings`, so a missing or an extra key fails
 * `npm run docs:check -- <code>` (tsc).
 *
 * The page order, the links and everything else shared lives in
 * config.mts and ShieldonHome.vue, which translators never edit.
 */

/** Every page of docs/guide/, by file name without `.md`. */
export type PageSlug =
  | 'README'
  | 'installation'
  | 'how-it-works'
  | 'configuration'
  | 'middleware'
  | 'frameworks'
  | 'rule-components'
  | 'honeypot'
  | 'scanner-probes'
  | 'cross-site-bans'
  | 'javascript-cookie'
  | 'captcha'
  | 'alerts'
  | 'edge-firewalls'
  | 'storage'
  | 'several-servers'
  | 'known-limitations'
  | 'extending'
  | 'without-middleware';

/** The sidebar groups, in config.mts order. */
export type SidebarGroup = 'gettingStarted' | 'protection' | 'operations' | 'beyond';

export interface TextDesc {
  title: string;
  desc: string;
}

export interface HomeStage {
  label: string;
  inspection: string;
  trigger: string;
  verdict: string;
}

/** The home page's strings (ShieldonHome.vue). */
export interface HomeStrings {
  /** The author's blog in this language, such as https://terryl.in/zh-tw/blog. */
  blogUrl: string;
  /** {version} and {go} are filled in from version.go and go.mod. */
  badge: string;
  title: string;
  subtitle: string;
  getStarted: string;
  readDocs: string;
  copy: string;
  copied: string;
  copyInstallLabel: string;
  verdictLabel: string;
  triggerLabel: string;
  stagesLabel: string;
  /** The five defense layers, in pipeline order. */
  stages: [HomeStage, HomeStage, HomeStage, HomeStage, HomeStage];
  capabilitiesTitle: string;
  /** Pipeline, middleware, edge sync, honeypot and probes, storage, dependencies. */
  capabilities: [TextDesc, TextDesc, TextDesc, TextDesc, TextDesc, TextDesc];
  setupTitle: string;
  setupTabsLabel: string;
  setupTabFrameworks: string;
  setupTabEdge: string;
  /** [before the link, the link, after the link] */
  setupMiddlewareNote: [string, string, string];
  setupFrameworksNote: [string, string, string];
  setupEdgeNote: [string, string];
  defaultsTitle: string;
  defaults: [{ strong: string; text: string }, { strong: string; text: string }, { strong: string; text: string }];
  previewTitle: string;
  previewTabsLabel: string;
  /** Layers, pipeline, honeypot, scanner probes. */
  diagramTabs: [string, string, string, string];
  /** The alt text of each diagram. */
  diagramAlts: [string, string, string, string];
  openDiagramLabel: string;
  /** [before the link, the link, after the link] */
  diagramNote: [string, string, string];
  principlesLabel: string;
  principles: [TextDesc, TextDesc, TextDesc];
  faqTitle: string;
  faqs: { q: string; a: string }[];
  footerNavLabel: string;
  footerDocs: string;
  footerIntegrations: string;
  footerProject: string;
  footerDocIndex: string;
  footerInstall: string;
  footerConfig: string;
  footerEdge: string;
  footerFrameworks: string;
  footerApiReference: string;
  footerChangelog: string;
  footerAuthor: string;
  footerBlog: string;
  footerLicensePrefix: string;
  footerLicenseLink: string;
  pcdiyEyebrow: string;
  pcdiyTitle: string;
  /** Contains `{link}`, where pcdiyLinkText is inserted as a link. */
  pcdiyDesc: string;
  pcdiyLinkText: string;
  pcdiyCta: string;
}

/** The labels of the default theme, for this language. */
export interface ThemeStrings {
  nav: {
    gettingStarted: string;
    protection: string;
    operations: string;
    apiReference: string;
    docsIndex: string;
    changelog: string;
    porting: string;
    phpVersion: string;
  };
  sidebar: {
    groups: Record<SidebarGroup, string>;
    pages: Record<PageSlug, string>;
  };
  editLink: string;
  footer: { message: string; copyright: string };
  outline: string;
  docFooter: { prev: string; next: string };
  lastUpdated: string;
  returnToTop: string;
  sidebarMenuLabel: string;
  darkModeSwitchLabel: string;
  lightModeSwitchTitle: string;
  darkModeSwitchTitle: string;
  langMenuLabel: string;
  skipToContent: string;
  notFound: { title: string; quote: string; linkLabel: string; linkText: string };
  search: {
    buttonText: string;
    buttonAriaLabel: string;
    displayDetails: string;
    resetButtonTitle: string;
    backButtonTitle: string;
    noResultsText: string;
    selectText: string;
    navigateText: string;
    closeText: string;
  };
}

export interface LocaleStrings {
  /** The language's own name, shown in the language menu. */
  label: string;
  /** BCP 47 tag, such as zh-TW; also the page's lang and the hreflang. */
  lang: string;
  dir?: 'ltr' | 'rtl';
  /** The site's description in this language (meta description). */
  description: string;
  /** The home page's title (followed by " | Shieldon for Go") and meta description. */
  homeTitle: string;
  homeDescription: string;
  themeConfig: ThemeStrings;
  home: HomeStrings;
}
