import {
  Button,
  Link,
  Stack,
  TableCell,
  TableRow,
  TextField,
} from '@mui/material';
import type {ReactNode, SubmitEvent} from 'react';
import {
  Form,
  Link as RouterLink,
  type LoaderFunctionArgs,
  useLoaderData,
  useLocation,
  useNavigate,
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

/** What the delivery server returned, or the error if it rejected a value in the URL. */
interface Loaded<T> {
  list?: T;
  error?: InvalidValueError;
}

async function load<T>(path: string): Promise<Loaded<T>> {
  try {
    return {list: await getJson<T>(path)};
  } catch (error) {
    if (error instanceof InvalidValueError) {
      return {error};
    }
    throw error;
  }
}

/** Requests the users in the period of the URL. Without a period, the delivery server chooses one. */
export function loadUsers({
  request,
}: LoaderFunctionArgs): Promise<Loaded<UserList>> {
  const {search} = new URL(request.url);
  return load(`/api/users${search}`);
}

interface UserSearchProps {
  /** The ID that the delivery server rejected. */
  id?: string;
  error?: InvalidValueError;
}

/** The form that opens the events of the user with the entered user ID. */
function UserSearch({id, error}: UserSearchProps) {
  const navigate = useNavigate();
  const open = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    const entered = new FormData(event.currentTarget).get('id') as string;
    void navigate(`/users/${encodeURIComponent(entered.trim())}`);
  };
  return (
    <Stack
      component="form"
      role="search"
      onSubmit={open}
      direction={{xs: 'column', sm: 'row'}}
      spacing={2}
      sx={{alignItems: 'start'}}
    >
      <TextField
        name="id"
        label="User ID"
        defaultValue={id}
        required
        error={error !== undefined}
        helperText={error?.message}
        sx={{width: {xs: '100%', sm: 360}}}
      />
      <Button type="submit" variant="contained" size="large">
        Find the user
      </Button>
    </Stack>
  );
}

interface DateFieldProps extends Loaded<UserList> {
  name: 'from' | 'to';
  label: string;
}

/** An input for a day of the period, with the day of the list, or the rejected one in the URL. */
function DateField({name, label, list, error}: DateFieldProps) {
  const [query] = useSearchParams();
  const invalid = error?.field === name;
  return (
    <TextField
      type="date"
      name={name}
      label={label}
      defaultValue={list?.[name] ?? query.get(name) ?? ''}
      required
      error={invalid}
      helperText={invalid && error.message}
      slotProps={{inputLabel: {shrink: true}}}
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
  const {list, error} = useLoaderData<Loaded<UserList>>();
  // The key gives the inputs the period of the new list when the operator opens another one.
  const {key} = useLocation();
  return (
    <>
      <PageHeading title="Users" />
      <Stack spacing={3}>
        <UserSearch />
        <Stack
          key={key}
          component={Form}
          direction={{xs: 'column', sm: 'row'}}
          spacing={2}
          sx={{alignItems: 'start'}}
        >
          <DateField name="from" label="From" list={list} error={error} />
          <DateField name="to" label="To" list={list} error={error} />
          <Button type="submit" variant="contained" size="large">
            Show
          </Button>
        </Stack>
        {list && (
          <>
            <DataTable
              headers={['Visitor ID', 'User ID', 'Last event at']}
              numberHeaders={['Events']}
              empty="No users had events in this period."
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
}: LoaderFunctionArgs): Promise<Loaded<EventList>> {
  const {search} = new URL(request.url);
  return load(`/api/users/${encodeURIComponent(params.id!)}${search}`);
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
  const {list, error} = useLoaderData<Loaded<EventList>>();
  const {key} = useLocation();
  return (
    <>
      <PageHeading title={list ? `User ID: ${id}` : 'Users'} />
      <Stack spacing={3}>
        {error && <UserSearch key={key} id={id} error={error} />}
        {list && (
          <EventTable
            list={list}
            idHeader="Visitor ID"
            idOf={event => <VisitorId id={event.visitor_id} />}
          />
        )}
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
