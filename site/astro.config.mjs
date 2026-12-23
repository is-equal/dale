import starlight from '@astrojs/starlight'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig, fontProviders, passthroughImageService } from 'astro/config'
import { sidebar } from './src/sidebar.mjs'

// The address on GitHub Pages. A search engine and a link preview need it whole.
const site = 'https://is-equal.github.io'
const base = '/dale'
const preview = `${site}${base}/preview.png`

const letters = { provider: fontProviders.google(), subsets: ['latin', 'latin-ext'] }

export default defineConfig({
  site,
  base,
  trailingSlash: 'always',
  fonts: [
    {
      ...letters,
      name: 'Overpass',
      cssVariable: '--font-overpass',
      weights: [400, 600, 900],
      fallbacks: ['Helvetica Neue', 'Arial', 'sans-serif'],
    },
    {
      ...letters,
      name: 'Overpass Mono',
      cssVariable: '--font-overpass-mono',
      weights: [400, 600],
      fallbacks: ['ui-monospace', 'Menlo', 'Consolas', 'monospace'],
    },
  ],
  vite: { plugins: [tailwindcss()] },
  image: { service: passthroughImageService() },
  // Curly quotes and long dashes would change "--name" and quoted text in the prose.
  markdown: { smartypants: false },
  integrations: [
    starlight({
      title: 'dale',
      defaultLocale: 'root',
      locales: {
        root: { label: 'English', lang: 'en' },
        'pt-br': { label: 'Português (BR)', lang: 'pt-BR' },
        // The Spanish is of Latin America. A search engine and the sitemap accept "es", not "es-419".
        es: { label: 'Español (LatAm)', lang: 'es' },
      },
      sidebar,
      routeMiddleware: './src/plugins/plain-description.ts',
      customCss: ['./src/styles/index.css'],
      favicon: '/favicon.svg',
      head: [
        { tag: 'meta', attrs: { property: 'og:image', content: preview } },
        { tag: 'meta', attrs: { property: 'og:image:width', content: '1200' } },
        { tag: 'meta', attrs: { property: 'og:image:height', content: '630' } },
        { tag: 'meta', attrs: { property: 'og:image:alt', content: 'dale' } },
        { tag: 'meta', attrs: { name: 'twitter:image', content: preview } },
      ],
      components: {
        Head: './src/components/overrides/Head.astro',
        ThemeProvider: './src/components/overrides/ThemeProvider.astro',
        ThemeSelect: './src/components/overrides/ThemeSelect.astro',
        Header: './src/components/overrides/Header.astro',
        Hero: './src/components/overrides/Hero.astro',
        Footer: './src/components/overrides/Footer.astro',
        Banner: './src/components/overrides/Banner.astro',
        PageTitle: './src/components/overrides/PageTitle.astro',
      },
    }),
  ],
})
