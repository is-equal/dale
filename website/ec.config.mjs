import { defineEcConfig } from '@astrojs/starlight/expressive-code'
import dale from '../editors/vscode/syntaxes/dale.tmLanguage.json' with { type: 'json' }
import { daleMeaning } from './src/plugins/dale-meaning.mjs'
import terminal from './src/plugins/terminal.tmLanguage.json' with { type: 'json' }
import { terminalCopy } from './src/plugins/terminal-copy.mjs'
import { unbrokenWords } from './src/plugins/unbroken-words.mjs'

/** @typedef {import('@astrojs/starlight/expressive-code').ExpressiveCodeTheme} Theme */

/** @param {Theme} theme */
function customizeTheme(theme) {
  withoutItalics(theme)
  theme.settings.push(
    // The theme gives no color to an error, and its red is close to the color of a value.
    { scope: ['invalid'], settings: { foreground: theme.colors['terminal.ansiRed'], fontStyle: 'underline' } },
    // The color stays the one of the other actions.
    { scope: ['support.function.delete'], settings: { fontStyle: 'bold' } },
  )
}

/**
 * The website does not load the italic of the code font, and a slanted copy looks broken.
 * @param {Theme} theme
 */
function withoutItalics(theme) {
  for (const { settings } of theme.settings) {
    if (settings.fontStyle?.includes('italic')) settings.fontStyle = ''
  }
}

/** @typedef {import('@astrojs/starlight/expressive-code').StarlightExpressiveCodeOptions} Options */
// TypeScript gives each capture of a JSON file the keys of the others, as undefined, and the type of a grammar refuses them.
const daleGrammar = /** @type {NonNullable<Exclude<Options['shiki'], boolean | undefined>['langs']>[number]} */ (dale)

/** @type {{ frame: 'none' }} */
const plain = { frame: 'none' }

export default defineEcConfig({
  themes: ['catppuccin-macchiato', 'catppuccin-latte'],
  customizeTheme,
  // WCAG asks for 4.5. Thin colored letters read badly there, and the pages of the website differ a little from the background of the theme.
  minSyntaxHighlightingColorContrast: 5.5,
  // Keeps the tabs, because a Makefile with spaces in their place does not run. content.css gives them their width.
  tabWidth: 0,
  shiki: { langs: [daleGrammar, terminal] },
  plugins: [daleMeaning(), unbrokenWords(), terminalCopy()],
  defaultProps: {
    wrap: true,
    hangingIndent: 2,
    overridesByLang: { dale: plain, bash: plain, make: plain, json: plain, terminal: { frame: 'terminal' } },
  },
  styleOverrides: {
    borderRadius: 'var(--dale-radius)',
    borderWidth: 'var(--dale-border)',
    borderColor: 'var(--dale-line)',
    codeFontFamily: 'var(--sl-font-mono)',
    codeFontSize: '0.9375rem',
    codeLineHeight: '1.65',
    frames: { shadowColor: 'transparent' },
  },
})
