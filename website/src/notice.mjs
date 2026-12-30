// What dale says before somebody depends on it. The banner shows it on the home page and on the page "install", where a
// person decides. A model can read only one page, so the text version of each page has it too.
export const notices = {
  root: { text: 'dale is new. The language can still change before 1.0.', plan: 'What comes in each version' },
  'pt-br': { text: 'A dale é nova. A linguagem ainda pode mudar antes da 1.0.', plan: 'O que vem em cada versão' },
  es: { text: 'dale es nueva. El lenguaje todavía puede cambiar antes de la 1.0.', plan: 'Qué llega en cada versión' },
}

/** @type {(locale: import('./address.mjs').Locale) => string} */
export const planAddress = (locale) => `${locale === 'root' ? '' : `/${locale}`}/blog/roadmap/`
