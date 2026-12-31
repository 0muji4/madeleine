// @vitest-environment node
import {readFileSync} from 'node:fs';
import {build} from 'rolldown';
import {expect, it} from 'vitest';

import bundle from '../rolldown.config.js';

it('matches the script that the delivery server embeds', async () => {
  const {output} = await build({...bundle, write: false});

  expect(
    readFileSync(bundle.output.file, 'utf8'),
    'run "npm run build:preview" in sdk/web',
  ).toBe(output[0].code);
});
