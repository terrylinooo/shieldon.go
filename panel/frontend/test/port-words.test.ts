import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { DICTIONARIES } from '../src/i18n';
import en from '../src/i18n/en';
import { PORT } from '../src/i18n/port';

/**
 * This port's words (src/i18n/port.ts, PANEL.md "The frontend's own
 * words"): every key the contract lists as speaking of the PHP package is
 * worded for Go in every language, and none of them still names the PHP
 * package's runtime, whatever an update of the copied dictionaries brings.
 */

/** The keys of the contract README's table in "The frontend's own words". */
function contractKeys(): string[] {
  const readme = readFileSync(resolve(process.cwd(), '../../contracts/panel/README.md'), 'utf8');
  const table = readme.split('| Key | Page | What it names |')[1]?.split('Three such texts')[0] ?? '';

  return [...table.matchAll(/^\| `([^`]+)` \|/gm)].map(([, key]) => key as string);
}

/** Words of the PHP package's runtime, which no message of this port says. */
const PHP_WORDS = /artisan|config\/[a-z]+\.php|(^|[\s(])\.env\b|laravel|composer|x-shieldon::|shieldon:[a-z]|TrustProxies|TrustedBotRule|viewShieldon|CACHE_STORE|PHP-FPM|\bPHP\b|shieldon\.[a-z_]+\.[a-z]/i;

describe("this port's words", () => {
  it('words every key the contract lists, in every language, over a key the copy has', () => {
    const keys = contractKeys();
    expect(keys.length).toBeGreaterThan(50);

    for (const [locale, words] of Object.entries(PORT)) {
      for (const key of keys) {
        expect(words, `${locale} ${key}`).toHaveProperty([key]);
        expect(en, key).toHaveProperty([key]);
        expect(DICTIONARIES[locale as keyof typeof DICTIONARIES][key as keyof typeof en], `${locale} ${key}`).toBe(words[key as keyof typeof words]);
      }
    }
  });

  it('names nothing of the PHP package', () => {
    for (const [locale, words] of Object.entries(PORT)) {
      for (const [key, text] of Object.entries(words)) {
        expect(PHP_WORDS.test(text), `${locale} ${key}: ${text}`).toBe(false);
      }
    }
  });

  it('catches the words it looks for', () => {
    for (const text of ['php artisan migrate', 'config/shieldon.php', 'in the app\'s .env', 'laravel/mcp', '<x-shieldon::cookie-script />', 'shieldon:ban', 'Laravel’s TrustProxies', 'TrustedBotRule', 'shieldon.rules.header.deny']) {
      expect(PHP_WORDS.test(text), text).toBe(true);
    }
    for (const text of ['setup.FirewallConfig.HeaderDeny', 'shieldon migrate', 'SHIELDON_DB_DRIVER', 'counters.driver', 'httpx.LoadEdgeRanges']) {
      expect(PHP_WORDS.test(text), text).toBe(false);
    }
  });
});
