import {
  Alert,
  Box,
  Card,
  CardContent,
  Link,
  Stack,
  TableCell,
  TableRow,
  Tooltip,
  Typography,
} from '@mui/material';
import {type ReactNode, useEffect, useState} from 'react';
import {Link as RouterLink, useLoaderData} from 'react-router';
import {
  type Count,
  getJson,
  type Live,
  LoggedOutError,
  type MinuteUsers,
} from './api.js';
import {DataTable, NumberCell} from './data_table.js';
import {PageHeading} from './page_heading.js';

/** The time between two updates in milliseconds. */
const updateInterval = 5000;

const countUsers = (users: number) =>
  `${users.toLocaleString('en')} ${users === 1 ? 'user' : 'users'}`;

/** A bar for the number of active users in each minute. */
function UsersChart({minutes}: {minutes: MinuteUsers[]}) {
  const highest = Math.max(...minutes.map(({users}) => users));
  return (
    <Box
      role="img"
      aria-label={`Active users per minute. The highest number is ${countUsers(highest)}.`}
    >
      <Typography variant="body2" sx={{color: 'text.secondary'}}>
        {highest.toLocaleString('en')}
      </Typography>
      <Stack
        direction="row"
        sx={{
          height: 120,
          borderTop: 1,
          borderBottom: 1,
          borderColor: 'divider',
        }}
      >
        {minutes.map(({minute, users}) => (
          <Tooltip key={minute} title={`${minute}: ${countUsers(users)}`}>
            <Stack
              sx={{
                flex: 1,
                px: '1px',
                alignItems: 'center',
                justifyContent: 'flex-end',
              }}
            >
              <Box
                sx={{
                  width: '100%',
                  maxWidth: 24,
                  bgcolor: 'primary.main',
                  borderRadius: '4px 4px 0 0',
                }}
                style={{height: `${(100 * users) / Math.max(highest, 1)}%`}}
              />
            </Stack>
          </Tooltip>
        ))}
      </Stack>
      <Stack direction="row" sx={{justifyContent: 'space-between'}}>
        {[minutes.at(0)!, minutes.at(-1)!].map(({minute}) => (
          <Typography
            key={minute}
            variant="body2"
            sx={{color: 'text.secondary'}}
          >
            {minute}
          </Typography>
        ))}
      </Stack>
    </Box>
  );
}

function Section({title, children}: {title: string; children: ReactNode}) {
  return (
    <Box component="section" sx={{minWidth: 0}}>
      <Typography variant="h6" component="h2" sx={{mb: 1}}>
        {title}
      </Typography>
      {children}
    </Box>
  );
}

interface CountTableProps {
  header: string;
  numberHeader: string;
  empty: string;
  counts: Count[];
}

function CountTable({header, numberHeader, empty, counts}: CountTableProps) {
  return (
    <DataTable headers={[header]} numberHeaders={[numberHeader]} empty={empty}>
      {counts.map(({name, count}) => (
        <TableRow key={name}>
          <TableCell sx={{overflowWrap: 'anywhere'}}>{name}</TableCell>
          <NumberCell value={count} />
        </TableRow>
      ))}
    </DataTable>
  );
}

/** Returns the numbers of the live view, which change every 5 seconds, and the error of the last update if it failed. */
function useLive(): {live: Live; error?: Error} {
  const loaded = useLoaderData<Live>();
  const [state, setState] = useState<{live: Live; error?: Error}>({
    live: loaded,
  });
  useEffect(() => {
    // Each update waits for the previous one, so that slow responses do not pile up.
    const timer = setTimeout(async () => {
      try {
        setState({live: await getJson<Live>('/api/live')});
      } catch (error) {
        setState({live: state.live, error: error as Error});
      }
    }, updateInterval);
    return () => clearTimeout(timer);
  }, [state]);
  return state;
}

/** The page with the numbers of active users and events in the past 30 minutes. */
export function LiveView() {
  const {live, error} = useLive();
  if (error instanceof LoggedOutError) {
    // The login screen appears in place of the page.
    throw error;
  }
  return (
    <>
      <PageHeading title="Live view">
        <Typography variant="body2" sx={{color: 'text.secondary'}}>
          As of {live.at}. Updates every 5 seconds.
        </Typography>
      </PageHeading>
      <Stack spacing={4}>
        {error && (
          <Alert severity="warning">
            The last update failed: {error.message}
          </Alert>
        )}
        <Section title="Active users">
          <Card variant="outlined">
            <CardContent>
              <Typography sx={{mb: 2}}>
                <Box component="span" sx={{typography: 'h4', mr: 1}}>
                  {live.active_users.toLocaleString('en')}
                </Box>
                {live.active_users === 1 ? 'user' : 'users'} in the past 30
                minutes
              </Typography>
              <UsersChart minutes={live.users_per_minute} />
            </CardContent>
          </Card>
        </Section>
        <Box
          sx={{
            display: 'grid',
            gridTemplateColumns: {
              xs: 'minmax(0, 1fr)',
              md: 'repeat(2, minmax(0, 1fr))',
            },
            gap: 4,
            alignItems: 'start',
          }}
        >
          <Section title="Active users by current page">
            <CountTable
              header="Path"
              numberHeader="Users"
              empty="No users are on a page."
              counts={live.pages}
            />
          </Section>
          <Section title="Events by name (past 30 minutes)">
            <CountTable
              header="Event name"
              numberHeader="Events"
              empty="No events occurred."
              counts={live.events}
            />
          </Section>
        </Box>
        <Section title="Popups (past 30 minutes)">
          <DataTable
            headers={['Headline']}
            numberHeaders={['Displays', 'Clicks', 'Closes']}
            empty="No popups were displayed, clicked or closed."
          >
            {live.popups.map(popup => (
              <TableRow key={popup.id}>
                <TableCell>
                  <Link component={RouterLink} to={`/popups/${popup.id}`}>
                    {popup.headline}
                  </Link>
                </TableCell>
                <NumberCell value={popup.displays} />
                <NumberCell value={popup.clicks} />
                <NumberCell value={popup.closes} />
              </TableRow>
            ))}
          </DataTable>
        </Section>
      </Stack>
    </>
  );
}
