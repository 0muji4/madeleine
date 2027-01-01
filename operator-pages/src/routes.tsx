import {Alert, Box, CircularProgress} from '@mui/material';
import {redirect, type RouteObject, useRouteError} from 'react-router';
import {getJson, LoggedOutError} from './api.js';
import {Layout} from './layout.js';
import {LiveView} from './live_view.js';
import {Login, Register} from './login.js';
import {PopupForm} from './popup_form.js';
import {PopupList} from './popup_list.js';
import {Results} from './results.js';
import {UserProperties} from './user_properties.js';
import {
  loadVisitorEvents,
  loadUserEvents,
  loadUsers,
  UserEvents,
  Users,
  VisitorEvents,
} from './users.js';

/** Shows the login screen when a request had no valid session, and the error otherwise. */
function LoadingError() {
  const error = useRouteError();
  if (error instanceof LoggedOutError) {
    return <Login />;
  }
  return <Alert severity="error">{(error as Error).message}</Alert>;
}

/** Shows the error of a page below the menu. */
function PageError() {
  const error = useRouteError();
  if (error instanceof LoggedOutError) {
    throw error;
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

/** The pages. */
export const routes: RouteObject[] = [
  {path: '/register', Component: Register},
  {
    loader: () => getJson('/api/operator'),
    Component: Layout,
    ErrorBoundary: LoadingError,
    HydrateFallback: Loading,
    children: [
      {
        ErrorBoundary: PageError,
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
          {
            path: '/popups/:id/results',
            loader: ({params}) => getJson(`/api/popups/${params.id}/results`),
            Component: Results,
          },
          {
            path: '/live',
            loader: () => getJson('/api/live'),
            Component: LiveView,
          },
          {path: '/users', loader: loadUsers, Component: Users},
          {path: '/users/:id', loader: loadUserEvents, Component: UserEvents},
          {
            path: '/users/visitors/:id',
            loader: loadVisitorEvents,
            Component: VisitorEvents,
          },
          {path: '/user-properties', Component: UserProperties},
        ],
      },
    ],
  },
];
