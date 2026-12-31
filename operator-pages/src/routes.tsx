import {Alert, Box, CircularProgress} from '@mui/material';
import {redirect, type RouteObject, useRouteError} from 'react-router';
import {getJson, LoggedOutError} from './api.js';
import {Layout} from './layout.js';
import {Login, Register} from './login.js';
import {PopupForm} from './popup_form.js';
import {PopupList} from './popup_list.js';

/** Shows the login screen when a request had no valid session, and the error otherwise. */
function LoadingError() {
  const error = useRouteError();
  if (error instanceof LoggedOutError) {
    return <Login />;
  }
  return <Alert severity="error">{(error as Error).message}</Alert>;
}

function Loading() {
  return (
    <Box sx={{display: 'grid', placeItems: 'center', minHeight: '100vh'}}>
      <CircularProgress aria-label="Loading" />
    </Box>
  );
}

/** The pages that this script draws. The delivery server draws the others. */
export const routes: RouteObject[] = [
  {path: '/register', Component: Register},
  {
    loader: () => getJson('/api/operator'),
    Component: Layout,
    ErrorBoundary: LoadingError,
    HydrateFallback: Loading,
    children: [
      {path: '/', loader: () => redirect('/popups')},
      {
        path: '/popups',
        loader: () => getJson('/api/popups'),
        Component: PopupList,
      },
      {
        path: '/popups/new',
        loader: () => getJson('/api/popups/new'),
        Component: PopupForm,
      },
      {
        path: '/popups/:id',
        loader: ({params}) => getJson(`/api/popups/${params.id}`),
        Component: PopupForm,
      },
      // The delivery server returns this script for its own pages only without a session, so this route leads to the login screen.
      {path: '*', element: null},
    ],
  },
];
