import { defineRouteMiddleware, type StarlightRouteData } from '@astrojs/starlight/route-data'
import { isWord, laterVersionOf } from '../version-plan.mjs'

type MenuEntry = StarlightRouteData['sidebar'][number]

/** The menu marks a word that arrives after the first version. */
export const onRequest = defineRouteMiddleware(({ locals }) => {
  locals.starlightRoute.sidebar.forEach(addTag)
})

function addTag(entry: MenuEntry) {
  if (entry.type === 'group') return entry.entries.forEach(addTag)
  const slug = entry.href.match(/reference\/[^/]+/)?.[0]
  if (!slug || !isWord(slug)) return
  const version = laterVersionOf([slug])
  if (version) entry.badge = { text: version.id, variant: 'default', class: 'version-tag' }
}
