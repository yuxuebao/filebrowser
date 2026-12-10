import dayjs from "dayjs";
import { createI18n } from "vue-i18n";

import("dayjs/locale/ar");
import("dayjs/locale/bg");
import("dayjs/locale/ca");
import("dayjs/locale/cs");
import("dayjs/locale/de");
import("dayjs/locale/el");
import("dayjs/locale/en");
import("dayjs/locale/es");
import("dayjs/locale/fr");
import("dayjs/locale/he");
import("dayjs/locale/hr");
import("dayjs/locale/hu");
import("dayjs/locale/is");
import("dayjs/locale/it");
import("dayjs/locale/ja");
import("dayjs/locale/ko");
import("dayjs/locale/lv");
import("dayjs/locale/nb");
import("dayjs/locale/nl");
import("dayjs/locale/nl-be");
import("dayjs/locale/pl");
import("dayjs/locale/pt-br");
import("dayjs/locale/pt");
import("dayjs/locale/ro");
import("dayjs/locale/ru");
import("dayjs/locale/sk");
import("dayjs/locale/sv");
import("dayjs/locale/tr");
import("dayjs/locale/uk");
import("dayjs/locale/vi");
import("dayjs/locale/zh-cn");
import("dayjs/locale/zh-tw");

// All i18n resources are loaded on demand instead of being bundled up front:
// only the active locale and the English fallback are ever needed at runtime,
// and shipping all 33 translations cost ~850kB in the first-load bundle.
const localeModules = import.meta.glob("./*.json", {
  import: "default",
}) as Record<string, () => Promise<Record<string, unknown>>>;

const FALLBACK_LOCALE = "en";

// detectLocale() and the language picker do not always match a shipped file
// (Swedish is only shipped as sv-se), so map those onto what actually exists.
const localeAliases: Record<string, string> = { sv: "sv-se" };

// dayjs names its locale files differently from the app's language tags.
const dayjsLocaleAliases: Record<string, string> = {
  no: "nb", // Norwegian Bokmål is the shipped dayjs locale
  "sv-se": "sv",
};

function localeResource(locale: string): string {
  const canonical = localeAliases[locale] ?? locale;
  if (localeModules[`./${canonical}.json`]) {
    return canonical;
  }
  const base = canonical.split("-")[0];
  if (localeModules[`./${base}.json`]) {
    return base;
  }
  return FALLBACK_LOCALE;
}

export function detectLocale() {
  // locale is an RFC 5646 language tag
  // https://developer.mozilla.org/en-US/docs/Web/API/Navigator/language
  let locale = navigator.language.toLowerCase();
  switch (true) {
    case /^ar\b/.test(locale):
      locale = "ar";
      break;
    case /^bg\b/.test(locale):
      locale = "bg";
      break;
    case /^cs\b/.test(locale):
      locale = "cs";
      break;
    case /^lv\b/.test(locale):
      locale = "lv";
      break;
    case /^he\b/.test(locale):
      locale = "he";
      break;
    case /^hr\b/.test(locale):
      locale = "hr";
      break;
    case /^hu\b/.test(locale):
      locale = "hu";
      break;
    case /^el.*/i.test(locale):
      locale = "el";
      break;
    case /^es\b/.test(locale):
      locale = "es";
      break;
    case /^en\b/.test(locale):
      locale = "en";
      break;
    case /^is\b/.test(locale):
      locale = "is";
      break;
    case /^it\b/.test(locale):
      locale = "it";
      break;
    case /^fr\b/.test(locale):
      locale = "fr";
      break;
    case /^pt-br\b/.test(locale):
      locale = "pt-br";
      break;
    case /^pt-pt\b/.test(locale):
    case /^pt\b/.test(locale):
      locale = "pt-pt";
      break;
    case /^ja\b/.test(locale):
      locale = "ja";
      break;
    case /^zh-tw\b/.test(locale):
      locale = "zh-tw";
      break;
    case /^zh-cn\b/.test(locale):
    case /^zh\b/.test(locale):
      locale = "zh-cn";
      break;
    case /^de\b/.test(locale):
      locale = "de";
      break;
    case /^ro\b/.test(locale):
      locale = "ro";
      break;
    case /^ru\b/.test(locale):
      locale = "ru";
      break;
    case /^pl\b/.test(locale):
      locale = "pl";
      break;
    case /^ko\b/.test(locale):
      locale = "ko";
      break;
    case /^sk\b/.test(locale):
      locale = "sk";
      break;
    case /^tr\b/.test(locale):
      locale = "tr";
      break;
    case /^uk\b/.test(locale):
      locale = "uk";
      break;
    case /^vi\b/.test(locale):
      locale = "vi";
      break;
    case /^sv-se\b/.test(locale):
    case /^sv\b/.test(locale):
      locale = "sv";
      break;
    case /^nl\b/.test(locale):
      locale = "nl";
      break;
    case /^nl-be\b/.test(locale):
      locale = "nl-be";
      break;
    case /^nb\b/.test(locale):
    case /^no\b/.test(locale):
      locale = "no";
      break;

    default:
      locale = "en";
  }

  return locale;
}

export const rtlLanguages = ["he", "ar"];

export const i18n = createI18n({
  locale: detectLocale(),
  fallbackLocale: FALLBACK_LOCALE,
  messages: {},
  // Composition API mode (the v11 default). legacy: true made
  // i18n.global.locale a plain string, so assigning `.value` threw a TypeError
  // and the app never mounted; it also mixed two different locale types between
  // i18n.global and useI18n(). Nothing in the codebase uses legacy-only APIs.
  legacy: false,
});

// The legacy/composition types of i18n.global differ, so narrow the two members
// used here to what both shapes actually expose.
const globalI18n = i18n.global as unknown as {
  availableLocales: string[];
  setLocaleMessage(locale: string, message: Record<string, unknown>): void;
  locale: { value: string };
};

// loadLocaleMessages fetches the messages for locale — plus the English
// fallback, so partial translations resolve — and registers them with vue-i18n.
// It returns the resource code that will actually be used, which may differ
// from locale (see localeAliases).
export async function loadLocaleMessages(locale: string): Promise<string> {
  const resource = localeResource(locale);
  const wanted =
    resource === FALLBACK_LOCALE
      ? [FALLBACK_LOCALE]
      : [FALLBACK_LOCALE, resource];

  await Promise.all(
    wanted.map(async (code) => {
      if (globalI18n.availableLocales.includes(code)) {
        return;
      }
      const load = localeModules[`./${code}.json`];
      if (!load) {
        return;
      }
      try {
        globalI18n.setLocaleMessage(code, await load());
      } catch (err) {
        // A missing chunk must never take the app down: stay on the fallback.
        console.error(`failed to load i18n messages for ${code}`, err);
      }
    })
  );

  return resource;
}

export const isRtl = (locale?: string) => {
  return rtlLanguages.includes(locale || i18n.global.locale.value);
};

export async function setLocale(locale: string) {
  const resource = await loadLocaleMessages(locale);
  dayjs.locale(dayjsLocaleAliases[resource] ?? resource);
  // according to doc u only need .value if legacy: false but they lied
  // https://vue-i18n.intlify.dev/guide/essentials/scope.html#local-scope-1
  globalI18n.locale.value = resource;
}

export function setHtmlLocale(locale: string) {
  const html = document.documentElement;
  html.lang = locale;
  if (isRtl(locale)) html.dir = "rtl";
  else html.dir = "ltr";
}

export default i18n;
