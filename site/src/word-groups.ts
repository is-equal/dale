import { wordGroups } from './sidebar.mjs'

/** The groups of words in one language. The id is the same in all languages. */
export function wordGroupsIn(lang: string) {
  return wordGroups.map(({ label, translations, items }) => ({
    id: label.toLowerCase().replaceAll(' ', '-'),
    label: (translations as Record<string, string>)[lang] ?? label,
    items: items as string[],
  }))
}
