import { recipeGroups, wordGroups } from './sidebar.mjs'

/** The groups of words in one language. The id is the same in all languages. */
export function wordGroupsIn(lang: string) {
  return groupsIn(wordGroups, lang)
}

/** The groups of recipes in one language. The id is the same in all languages. */
export function recipeGroupsIn(lang: string) {
  return groupsIn(recipeGroups, lang)
}

function groupsIn(groups: typeof wordGroups, lang: string) {
  return groups.map(({ label, translations, items }) => ({
    id: label.toLowerCase().replaceAll(' ', '-'),
    label: (translations as Record<string, string>)[lang] ?? label,
    items: items as string[],
  }))
}
