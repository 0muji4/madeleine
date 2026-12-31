import createCache from '@emotion/cache';
import {CacheProvider} from '@emotion/react';
import {CssBaseline, ThemeProvider} from '@mui/material';
import {createRoot} from 'react-dom/client';
import {createBrowserRouter} from 'react-router';
import {RouterProvider} from 'react-router/dom';
import {routes} from './routes.js';
import {theme} from './theme.js';

// The Content Security Policy allows only the style elements with the nonce of the page.
const {nonce} = document.querySelector<HTMLElement>('script[nonce]')!;
const cache = createCache({key: 'css', nonce});

createRoot(document.getElementById('root')!).render(
  <CacheProvider value={cache}>
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <RouterProvider router={createBrowserRouter(routes)} />
    </ThemeProvider>
  </CacheProvider>,
);
