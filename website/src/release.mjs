import { sidebar } from './sidebar.mjs'

/** The newest version that a person can install. The top bar shows it. */
export const release = '0.1.2'

// The words after the number, for a screen reader.
export const whatIsNew = { root: 'what is new', 'pt-br': 'novidades', es: 'novedades' }

/**
 * The page that says what a version brings: its post, or the list of posts while the post does not exist.
 * @param {string} version
 */
export function newsOf(version) {
  const post = `blog/dale-${version.replace(/\.0$/, '').replaceAll('.', '-')}`
  return sidebar.includes(post) ? post : 'blog'
}
