/** Examines the plan of src/versions.mjs and gives one line of text for each problem. */
export function versionProblems({ versions, notPlanned, statuses, words, locales }) {
  const listed = versions.flatMap(({ id, words }) => words.map((word) => ({ id, word })))
  const named = versions.flatMap(({ id, deprecated = [] }) => deprecated.flatMap(({ word, replacement }) => [word, replacement].map((word) => ({ id, word }))))
  return [
    ...repeated(versions.map(({ id }) => id)).map((id) => `${id}: two versions have this id`),
    ...versions.filter(({ status }) => !Object.hasOwn(statuses, status)).map(({ id, status }) => `${id}: the status ${status} does not exist`),
    ...[...listed, ...named].filter(({ word }) => !words.includes(word)).map(({ id, word }) => `${id}: ${word} is not a word of src/sidebar.mjs`),
    ...repeated(listed.map(({ word }) => word)).map((word) => `${word}: the word arrives twice`),
    ...versions.flatMap(({ id, name, goal, features }) => missingTexts(id, [name, goal, ...features.flatMap(textsOf)], locales)),
    ...missingTexts('not planned', notPlanned.flatMap(textsOf), locales),
    ...missingTexts('statuses', Object.values(statuses).flatMap(Object.values), locales),
  ]
}

function textsOf({ label, href }) {
  return href ? [label, href] : [label]
}

function missingTexts(place, texts, locales) {
  return texts.flatMap((text) => locales.filter((locale) => !text[locale]).map((locale) => `${place}: "${text.root}" has no text in "${locale}"`))
}

function repeated(items) {
  return [...new Set(items.filter((item, index) => items.indexOf(item) !== index))]
}
