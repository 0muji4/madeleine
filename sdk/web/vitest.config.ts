import {defineConfig} from 'vitest/config';

export default defineConfig({
  test: {
    environment: 'happy-dom',
    environmentOptions: {
      // The form for popups has iframes.
      happyDOM: {settings: {enableIframePageLoading: true}},
    },
    include: ['src/**/*_test.ts', 'preview/**/*_test.ts'],
  },
});
