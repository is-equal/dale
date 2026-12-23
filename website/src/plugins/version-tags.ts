import { defineRouteMiddleware, type StarlightRouteData } from '@astrojs/starlight/route-data'
import { deprecatedLabel, deprecationOf, isWord, laterVersionOf } from '../version-plan.mjs'

type MenuEntry = StarlightRouteData['sidebar'][number]

/** The menu marks a deprecated word, and a word that arrives after the first version. */
export const onRequest = defineRouteMiddleware(({ locals }) => {
  const { sidebar, locale } = locals.starlightRoute
  const label = deprecatedLabel[(locale ?? 'root') as keyof typeof deprecatedLabel]
  sidebar.forEach((entry) => addTags(entry, label))
})

function addTags(entry: MenuEntry, label: string) {
  if (entry.type === 'group') return entry.entries.forEach((inner) => addTags(inner, label))
  const slug = entry.href.match(/reference\/[^/]+/)?.[0]
  if (!slug || !isWord(slug)) return
  const version = laterVersionOf([slug])
  if (deprecationOf(slug)) entry.badge = { text: label, variant: 'default', class: 'version-tag deprecated' }
  else if (version) entry.badge = { text: version.id, variant: 'default', class: 'version-tag' }
}
