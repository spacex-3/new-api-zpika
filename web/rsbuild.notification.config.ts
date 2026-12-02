import path from 'node:path'

import { defineConfig } from '@rsbuild/core'
import { pluginReact } from '@rsbuild/plugin-react'
import { pluginTailwindcss } from '@rsbuild/plugin-tailwindcss'

// Independent entry: does not import the new-api router, API client or stores.
export default defineConfig({
  plugins: [pluginReact(), pluginTailwindcss({ optimize: false })],
  source: { entry: { index: './src/notification-center.tsx' } },
  resolve: { alias: { '@': path.resolve(import.meta.dirname, 'src') } },
  html: { title: 'new-api · Bark notification center' },
  output: {
    distPath: { root: '../extensions/notification-center/ui' },
    cleanDistPath: true,
  },
  server: { publicDir: false },
  performance: { buildCache: false },
})
