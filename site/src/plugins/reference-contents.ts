import { defineRouteMiddleware } from '@astrojs/starlight/route-data'
import { wordGroupsIn } from '../word-groups'

/** Starlight lists only the titles of the Markdown, and PageList.astro writes the titles of the groups. */
export const onRequest = defineRouteMiddleware(({ locals }) => {
  const { id, lang, toc } = locals.starlightRoute
  if (!toc || !/^(?:[^/]+\/)?reference$/.test(id)) return
  const groups = wordGroupsIn(lang).map(({ id, label }) => ({ depth: 2, slug: id, text: label, children: [] }))
  // The first item is the top of the page.
  toc.items.splice(1, 0, ...groups)
})
