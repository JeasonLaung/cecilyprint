import deFlag from 'flag-icons/flags/4x3/de.svg'
import esFlag from 'flag-icons/flags/4x3/es.svg'
import frFlag from 'flag-icons/flags/4x3/fr.svg'
import gbFlag from 'flag-icons/flags/4x3/gb.svg'
import itFlag from 'flag-icons/flags/4x3/it.svg'
import nlFlag from 'flag-icons/flags/4x3/nl.svg'
import plFlag from 'flag-icons/flags/4x3/pl.svg'
import roFlag from 'flag-icons/flags/4x3/ro.svg'
import ruFlag from 'flag-icons/flags/4x3/ru.svg'
import uaFlag from 'flag-icons/flags/4x3/ua.svg'

const flagByLanguage: Record<string, string> = {
  en: gbFlag,
  de: deFlag,
  fr: frFlag,
  it: itFlag,
  es: esFlag,
  nl: nlFlag,
  pl: plFlag,
  ro: roFlag,
  ru: ruFlag,
  uk: uaFlag,
}

export default function LanguageFlag({ code }: { code: string }) {
  const src = flagByLanguage[code.toLowerCase()]
  return src ? <img src={src} alt="" aria-hidden="true" style={{ width: 24, height: 16, objectFit: 'cover', borderRadius: 2, display: 'block' }} /> : <>{code}</>
}
