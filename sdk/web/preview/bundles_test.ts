// @vitest-environment node
import {readFileSync} from 'node:fs';
import {build} from 'rolldown';
import {describe, expect, it} from 'vitest';

import bundles from '../rolldown.config.js';

describe('the bundles that the delivery server embeds', () => {
  it.each(bundles)(
    '$output.file is built from the current $input',
    async bundle => {
      const {output} = await build({...bundle, write: false});

      expect(
        readFileSync(bundle.output.file, 'utf8'),
        'run "npm run build:preview" in sdk/web',
      ).toBe(output[0].code);
    },
  );
});
