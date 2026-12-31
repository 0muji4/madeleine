import {
  Button,
  Link,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import type {ReactNode} from 'react';
import {Link as RouterLink, useLoaderData} from 'react-router';
import type {ListedPopup} from './api.js';

const headers = [
  'Headline',
  'Where to show',
  'Delivery period',
  'Priority',
  'Audience',
  'Control group',
  'Results',
];

const datetime = (value: string) => value.replace('T', ' ');

/** A line of less important text in a cell. */
function Detail({children}: {children: ReactNode}) {
  return (
    <Typography variant="body2" sx={{color: 'text.secondary'}}>
      {children}
    </Typography>
  );
}

function redisplay(days: number): string {
  if (days === 0) {
    return 'Shown only once';
  }
  return `Shown again every ${days} ${days === 1 ? 'day' : 'days'}`;
}

function PopupRow({popup}: {popup: ListedPopup}) {
  return (
    <TableRow hover sx={{verticalAlign: 'top'}}>
      <TableCell sx={{minWidth: 220}}>
        <Link
          component={RouterLink}
          to={`/popups/${popup.id}`}
          sx={{fontWeight: 600}}
        >
          {popup.headline}
        </Link>
        <Detail>Registered at {datetime(popup.registered_at)}</Detail>
      </TableCell>
      <TableCell>
        {popup.path && (
          <div>
            Website: {popup.path}
            <Detail>
              {popup.path_match === 'exact' ? 'Exact match' : 'Prefix match'}
            </Detail>
          </div>
        )}
        {popup.ios_screen && <div>iOS app: {popup.ios_screen}</div>}
        {popup.android_screen && <div>Android app: {popup.android_screen}</div>}
      </TableCell>
      <TableCell sx={{whiteSpace: 'nowrap'}}>
        {datetime(popup.starts_at)} –<br />
        {datetime(popup.ends_at)}
        <Detail>{redisplay(popup.redisplay_days)}</Detail>
      </TableCell>
      <TableCell>{popup.priority}</TableCell>
      <TableCell sx={{minWidth: 240}}>{popup.audience}</TableCell>
      <TableCell>
        {popup.holdout_percent ? `${popup.holdout_percent}%` : 'None'}
      </TableCell>
      <TableCell>
        <Link href={`/popups/${popup.id}/results`}>Results</Link>
      </TableCell>
    </TableRow>
  );
}

/** The page with the registered popups. */
export function PopupList() {
  const popups = useLoaderData<ListedPopup[]>();
  return (
    <>
      <title>Popups – Madeleine</title>
      <Stack
        direction="row"
        sx={{justifyContent: 'space-between', alignItems: 'center', mb: 3}}
      >
        <Typography variant="h5" component="h1">
          Popups
        </Typography>
        <Button variant="contained" component={RouterLink} to="/popups/new">
          Register a popup
        </Button>
      </Stack>
      <TableContainer component={Paper} variant="outlined">
        <Table>
          <TableHead>
            <TableRow>
              {headers.map(header => (
                <TableCell key={header}>{header}</TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {popups.map(popup => (
              <PopupRow key={popup.id} popup={popup} />
            ))}
            {popups.length === 0 && (
              <TableRow>
                <TableCell colSpan={headers.length}>
                  No popups are registered.
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
    </>
  );
}
