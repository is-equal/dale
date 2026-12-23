import { defineEcConfig } from '@astrojs/starlight/expressive-code'
import dale from '../editors/vscode/syntaxes/dale.tmLanguage.json' with { type: 'json' }
import { daleMeaning } from './src/plugins/dale-meaning.mjs'
import terminal from './src/plugins/terminal.tmLanguage.json' with { type: 'json' }
import { terminalCopy } from './src/plugins/terminal-copy.mjs'
import { unbrokenWords } from './src/plugins/unbroken-words.mjs'

// Overpass Mono has no italic, and a slanted copy looks broken.
function withoutItalics(theme) {
  for (const { settings } of theme.settings) {
    if (settings.fontStyle?.includes('italic')) settings.fontStyle = ''
  }
}

const plain = { frame: 'none' }

export default defineEcConfig({
  themes: ['catppuccin-macchiato', 'catppuccin-latte'],
  customizeTheme: withoutItalics,
  minSyntaxHighlightingColorContrast: 4.5,
  shiki: { langs: [dale, terminal] },
  plugins: [daleMeaning(), unbrokenWords(), terminalCopy()],
  defaultProps: {
    wrap: true,
    hangingIndent: 2,
    overridesByLang: { dale: plain, bash: plain, make: plain, json: plain, terminal: { frame: 'terminal' } },
  },
  styleOverrides: {
    borderRadius: 'var(--dale-radius)',
    borderWidth: '2px',
    borderColor: 'var(--dale-line)',
    codeFontFamily: 'var(--sl-font-mono)',
    codeFontSize: '0.9375rem',
    codeLineHeight: '1.65',
    frames: { shadowColor: 'transparent' },
  },
})
