import {defineConfig} from 'vitest/config';

export default defineConfig({
  test: {
    environment: 'happy-dom',
    include: ['src/**/*_test.ts'],
    // 最初のテストを加える PR で外す。
    passWithNoTests: true,
  },
});
