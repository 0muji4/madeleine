import {Button, Link, TableCell, TableRow, Typography} from '@mui/material';
import type {ReactNode} from 'react';
import {Link as RouterLink, useLoaderData} from 'react-router';
import type {ListedPopup} from './api.js';
import {DataTable} from './data_table.js';
import {PageHeading} from './page_heading.js';

const headers = [
  'Headline',
  'Where to show',
  'Delivery period',
  'Priority',
  'Audience',
  'Comparison',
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
        {popup.treatment_percent
          ? `Treatment group: ${popup.treatment_percent}%`
          : 'None'}
      </TableCell>
      <TableCell>
        <Link component={RouterLink} to={`/popups/${popup.id}/results`}>
          Results
        </Link>
      </TableCell>
    </TableRow>
  );
}

/** The page with the registered popups. */
export function PopupList() {
  const popups = useLoaderData<ListedPopup[]>();
  return (
    <>
      <PageHeading title="Popups">
        <Button variant="contained" component={RouterLink} to="/popups/new">
          Register a popup
        </Button>
      </PageHeading>
      <DataTable headers={headers} empty="No popups are registered.">
        {popups.map(popup => (
          <PopupRow key={popup.id} popup={popup} />
        ))}
      </DataTable>
    </>
  );
}
