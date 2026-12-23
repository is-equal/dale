import starlight from '@astrojs/starlight'
import { defineConfig, fontProviders, passthroughImageService } from 'astro/config'
import { sidebar } from './src/sidebar.mjs'

const letters = { provider: fontProviders.google(), subsets: ['latin', 'latin-ext'] }

export default defineConfig({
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
  image: { service: passthroughImageService() },
  // Curly quotes and long dashes would change "--name" and quoted text in the prose.
  markdown: { smartypants: false },
  integrations: [
    starlight({
      title: 'dale',
      defaultLocale: 'root',
      locales: {
        root: { label: 'Português', lang: 'pt-BR' },
        es: { label: 'Español', lang: 'es-419' },
        en: { label: 'English', lang: 'en' },
      },
      sidebar,
      routeMiddleware: './src/plugins/plain-description.ts',
      customCss: ['./src/styles/dale.css'],
      favicon: '/favicon.svg',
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
