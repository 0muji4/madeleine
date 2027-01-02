import {
  Button,
  Link,
  Stack,
  TableCell,
  TableRow,
  TextField,
} from '@mui/material';
import type {ReactNode} from 'react';
import {
  Form,
  Link as RouterLink,
  type LoaderFunctionArgs,
  useLoaderData,
  useLocation,
  useParams,
  useSearchParams,
} from 'react-router';
import {
  type EventList,
  getJson,
  InvalidValueError,
  type RecordedEvent,
  type UserList,
} from './api.js';
import {DataTable, NumberCell} from './data_table.js';
import {PageHeading} from './page_heading.js';

/** The users that the delivery server returned, or the error if it rejected a value in the URL. */
interface LoadedUsers {
  list?: UserList;
  error?: InvalidValueError;
}

/** Requests the users that the URL selects. Without a period, the delivery server chooses one. */
export async function loadUsers({
  request,
}: LoaderFunctionArgs): Promise<LoadedUsers> {
  const {search} = new URL(request.url);
  try {
    return {list: await getJson<UserList>(`/api/users${search}`)};
  } catch (error) {
    if (error instanceof InvalidValueError) {
      return {error};
    }
    throw error;
  }
}

interface FilterFieldProps extends LoadedUsers {
  name: 'visitor_id' | 'user_id' | 'from' | 'to';
  label: string;
}

/** An input for an ID or a day, with the value in the URL. Without a day in the URL, it has the one that the delivery server chose. */
function FilterField({name, label, list, error}: FilterFieldProps) {
  const [query] = useSearchParams();
  const invalid = error?.field === name;
  const isDay = name === 'from' || name === 'to';
  return (
    <TextField
      type={isDay ? 'date' : 'text'}
      name={name}
      label={label}
      defaultValue={(isDay && list?.[name]) || query.get(name) || ''}
      required={isDay}
      error={invalid}
      helperText={invalid && error.message}
      slotProps={{inputLabel: {shrink: isDay || undefined}}}
      sx={{width: {sm: isDay ? 170 : 300}}}
    />
  );
}

/** The link to the next page of a list. */
function NextPage({query}: {query: string}) {
  return (
    query && (
      <Button
        component={RouterLink}
        to={{search: query}}
        variant="outlined"
        sx={{alignSelf: 'start'}}
      >
        Next page
      </Button>
    )
  );
}

/** The visitor ID, which opens the page of its events. */
function VisitorId({id}: {id: string}) {
  return (
    <Link
      component={RouterLink}
      to={`/users/visitors/${encodeURIComponent(id)}`}
    >
      {id}
    </Link>
  );
}

/** The user ID, which opens the page of its events, or that no user was logged in. */
function UserId({id}: {id: string}) {
  return id ? (
    <Link component={RouterLink} to={`/users/${encodeURIComponent(id)}`}>
      {id}
    </Link>
  ) : (
    'Not logged in'
  );
}

/** The page with the users who had events in a period. */
export function Users() {
  const {list, error} = useLoaderData<LoadedUsers>();
  // The key gives the inputs the period of the new list when the operator opens another one.
  const {key} = useLocation();
  return (
    <>
      <PageHeading title="Users" />
      <Stack spacing={3}>
        <Stack
          key={key}
          component={Form}
          direction={{xs: 'column', sm: 'row'}}
          spacing={2}
          useFlexGap
          sx={{alignItems: {xs: 'stretch', sm: 'start'}, flexWrap: 'wrap'}}
        >
          <FilterField
            name="visitor_id"
            label="Visitor ID"
            list={list}
            error={error}
          />
          <FilterField
            name="user_id"
            label="User ID"
            list={list}
            error={error}
          />
          <FilterField name="from" label="From" list={list} error={error} />
          <FilterField name="to" label="To" list={list} error={error} />
          <Button
            type="submit"
            variant="contained"
            size="large"
            sx={{height: 56}}
          >
            Show
          </Button>
        </Stack>
        {list && (
          <>
            <DataTable
              headers={['Visitor ID', 'User ID', 'Last event at']}
              numberHeaders={['Events']}
              empty="No events in this period. Choose a longer period."
            >
              {list.users.map(
                ({visitor_id, user_id, events, last_event_at}) => (
                  <TableRow key={`${visitor_id} ${user_id}`}>
                    <TableCell>
                      <VisitorId id={visitor_id} />
                    </TableCell>
                    <TableCell>
                      <UserId id={user_id} />
                    </TableCell>
                    <TableCell sx={{whiteSpace: 'nowrap'}}>
                      {last_event_at}
                    </TableCell>
                    <NumberCell value={events} />
                  </TableRow>
                ),
              )}
            </DataTable>
            <NextPage query={list.next} />
          </>
        )}
      </Stack>
    </>
  );
}

/** Requests the events of the user with the user ID in the URL. */
export function loadUserEvents({
  params,
  request,
}: LoaderFunctionArgs): Promise<EventList> {
  const {search} = new URL(request.url);
  return getJson(`/api/users/${encodeURIComponent(params.id!)}${search}`);
}

/** Requests the events of the visitor with the visitor ID in the URL. */
export function loadVisitorEvents({
  params,
  request,
}: LoaderFunctionArgs): Promise<EventList> {
  const {search} = new URL(request.url);
  return getJson(
    `/api/users/visitors/${encodeURIComponent(params.id!)}${search}`,
  );
}

interface EventTableProps {
  list: EventList;
  /** The header and the value of the column with the other kind of ID. */
  idHeader: string;
  idOf: (event: RecordedEvent) => ReactNode;
}

function EventTable({list, idHeader, idOf}: EventTableProps) {
  return (
    <>
      <DataTable
        headers={[
          'Occurred at',
          'Event name',
          'URL',
          'Event parameters',
          idHeader,
          'Received at',
        ]}
        empty="No events in the past 2 months."
      >
        {list.events.map(event => (
          <TableRow key={event.id}>
            <TableCell sx={{whiteSpace: 'nowrap'}}>
              {event.occurred_at}
            </TableCell>
            <TableCell>{event.name}</TableCell>
            <TableCell sx={{overflowWrap: 'anywhere', minWidth: 200}}>
              {event.url}
            </TableCell>
            <TableCell sx={{overflowWrap: 'anywhere', minWidth: 200}}>
              {event.params}
            </TableCell>
            <TableCell>{idOf(event)}</TableCell>
            <TableCell sx={{whiteSpace: 'nowrap'}}>
              {event.received_at}
            </TableCell>
          </TableRow>
        ))}
      </DataTable>
      <NextPage query={list.next} />
    </>
  );
}

/** The page with the events of a user in all browsers. */
export function UserEvents() {
  const {id} = useParams();
  const list = useLoaderData<EventList>();
  return (
    <>
      <PageHeading title={`User ID: ${id}`} />
      <Stack spacing={3}>
        <EventTable
          list={list}
          idHeader="Visitor ID"
          idOf={event => <VisitorId id={event.visitor_id} />}
        />
      </Stack>
    </>
  );
}

/** The page with the events of a visitor, who can be several users. */
export function VisitorEvents() {
  const {id} = useParams();
  const list = useLoaderData<EventList>();
  return (
    <>
      <PageHeading title={`Visitor ID: ${id}`} />
      <Stack spacing={3}>
        <EventTable
          list={list}
          idHeader="User ID"
          idOf={event => <UserId id={event.user_id} />}
        />
      </Stack>
    </>
  );
}
