const nextTag = /<!--[\s\S]*?-->|<(\/?)([a-z][\w-]*)((?:"[^"]*"|'[^']*'|[^"'>])*?)(\/?)>/gi
const voidTags = new Set(['br', 'hr', 'img', 'input', 'link', 'meta', 'source', 'wbr'])
const rawTags = new Set(['script', 'style', 'textarea'])

/**
 * @typedef {Record<string, string | undefined>} Attributes
 * @typedef {{ name: string, attributes: Attributes, children: Part[] }} Tag
 * @typedef {Tag | string} Part A text is a string.
 */

/**
 * Reads the HTML that the build writes. It accepts only HTML that closes each tag, as Astro does.
 * @param {string} html
 */
export function parseHtml(html) {
  /** @type {Tag} */
  const root = { name: 'root', attributes: {}, children: [] }
  const open = [root]
  const innermost = () => open[open.length - 1]
  let end = 0
  nextTag.lastIndex = 0
  for (let match; (match = nextTag.exec(html)); ) {
    const [tag, closes, rawName, attributeText, closesItself] = match
    addText(innermost(), html.slice(end, match.index))
    end = nextTag.lastIndex
    if (!rawName) continue
    const name = rawName.toLowerCase()
    if (closes) {
      const { name: opened } = innermost()
      if (opened !== name) throw new Error(`${tag} closes <${opened}>`)
      open.pop()
      continue
    }
    /** @type {Tag} */
    const node = { name, attributes: attributesOf(attributeText), children: [] }
    innermost().children.push(node)
    if (rawTags.has(name)) {
      const close = html.indexOf(`</${name}>`, end)
      node.children.push(name === 'textarea' ? decode(html.slice(end, close)) : html.slice(end, close))
      nextTag.lastIndex = end = close + name.length + 3
    } else if (!closesItself && !voidTags.has(name)) open.push(node)
  }
  if (open.length > 1) throw new Error(`<${innermost().name}> is not closed`)
  return root
}

/** @type {(parent: Tag, text: string) => void} */
function addText(parent, text) {
  if (text) parent.children.push(decode(text))
}

/** @type {(text: string) => Attributes} */
export function attributesOf(text) {
  const found = text.matchAll(/([^\s"'=<>/]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?/g)
  return Object.fromEntries([...found].map(([, name, double, single, bare]) => [name.toLowerCase(), decode(double ?? single ?? bare ?? '')]))
}

/** @param {string} text */
export function decode(text) {
  /** @type {Record<string, string>} */
  const names = { amp: '&', quot: '"', apos: "'", lt: '<', gt: '>', nbsp: ' ' }
  return text.replace(/&(?:#(x?)([\da-f]+)|(amp|quot|apos|lt|gt|nbsp));/gi, (_, hex, digits, name) =>
    digits ? String.fromCodePoint(parseInt(digits, hex ? 16 : 10)) : names[name.toLowerCase()],
  )
}

/** @type {(node: Part, name: string) => boolean} */
export function hasClass(node, name) {
  return typeof node !== 'string' && (node.attributes.class ?? '').split(/\s+/).includes(name)
}

/**
 * Every tag inside this one, in the order of the page.
 * @type {(node: Tag) => Tag[]}
 */
export function descendants(node) {
  return node.children.filter((child) => typeof child !== 'string').flatMap((child) => [child, ...descendants(child)])
}

/** @type {(node: Pick<Tag, 'children'> | string) => string} */
export function textOf(node) {
  return typeof node === 'string' ? node : node.children.map(textOf).join('')
}
