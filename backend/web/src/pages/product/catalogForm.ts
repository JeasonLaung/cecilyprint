import type { I18nLanguage } from '../../api/system'

export function orderedTranslations<T extends { locale: string }>(
  existing: T[] | undefined,
  languages: I18nLanguage[],
  blank: (locale: string) => T,
): T[] {
  const enabled = new Set(languages.map(language => language.code))
  return [
    ...languages.map(language => existing?.find(item => item.locale === language.code) ?? blank(language.code)),
    ...(existing ?? []).filter(item => !enabled.has(item.locale)),
  ]
}

export function languageLabel(language: I18nLanguage) {
  return `${language.native_name || language.name} · ${language.code.toUpperCase()}`
}
