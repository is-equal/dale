import { defineRouteMiddleware, type StarlightRouteData } from '@astrojs/starlight/route-data'

type MenuEntry = StarlightRouteData['sidebar'][number]
type MenuLink = Extract<MenuEntry, { type: 'link' }>

/** The menu shows only the section of the page, because the top bar already shows the sections. */
export const onRequest = defineRouteMiddleware(({ locals }) => {
  const route = locals.starlightRoute
  const section = route.sidebar.find((entry) => linksOf(entry).some(({ isCurrent }) => isCurrent))
  if (!section) return

  // A section of one page has no menu.
  route.sidebar = section.type === 'group' ? section.entries : []
  route.hasSidebar = route.sidebar.length > 0

  const pages = new Set(route.sidebar.flatMap(linksOf).map(({ href }) => href))
  const { prev, next } = route.pagination
  // The last step of the tutorial goes on to the reference.
  const isTutorial = /(?:^|\/)learn\//.test(route.id)
  route.pagination = {
    prev: prev && pages.has(prev.href) ? prev : undefined,
    next: next && (pages.has(next.href) || isTutorial) ? next : undefined,
  }
})

function linksOf(entry: MenuEntry): MenuLink[] {
  return entry.type === 'link' ? [entry] : entry.entries.flatMap(linksOf)
}
