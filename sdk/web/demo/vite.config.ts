import {defineConfig} from 'vite';

export default defineConfig({
  server: {
    // Forward requests for paths starting with /madeleine/ to the delivery server, as the website's load balancer does.
    proxy: {'/madeleine/': 'http://localhost:8080'},
  },
});
