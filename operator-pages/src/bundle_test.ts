// @vitest-environment node
import {readFileSync} from 'node:fs';
import {join} from 'node:path';
import {build} from 'rolldown';
import {expect, it} from 'vitest';

import config, {outputDirectory} from '../rolldown.config.js';

it('matches the files that the delivery server embeds', async () => {
  const {output} = await build({...config, write: false});

  for (const file of output) {
    expect(
      readFileSync(join(outputDirectory, file.fileName), 'utf8') ===
        (file.type === 'chunk' ? file.code : file.source),
      `${file.fileName} is old: run "npm run build" in operator-pages`,
    ).toBe(true);
  }
});
