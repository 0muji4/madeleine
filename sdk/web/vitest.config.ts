import {defineConfig} from 'vitest/config';

export default defineConfig({
  test: {
    environment: 'happy-dom',
    include: ['src/**/*_test.ts', 'preview/**/*_test.ts'],
  },
});
