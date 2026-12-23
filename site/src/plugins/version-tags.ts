import { defineRouteMiddleware, type StarlightRouteData } from '@astrojs/starlight/route-data'
import { isWord, laterClasses, versionOfWord } from '../version-plan.mjs'

type MenuEntry = StarlightRouteData['sidebar'][number]

/** Each word of the menu gets the tag of its version. The choice of the reader shows it or hides it. */
export const onRequest = defineRouteMiddleware(({ locals }) => {
  locals.starlightRoute.sidebar.forEach(addTags)
})

function addTags(entry: MenuEntry) {
  if (entry.type === 'group') return entry.entries.forEach(addTags)
  const slug = entry.href.match(/reference\/[^/]+/)?.[0]
  if (!slug || !isWord(slug)) return
  const version = versionOfWord(slug)
  entry.badge = { text: version.id, variant: 'default', class: `version-tag ${laterClasses(version)}` }
}
