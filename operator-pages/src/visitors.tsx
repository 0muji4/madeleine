import {
  Button,
  Link,
  Stack,
  TableCell,
  TableRow,
  TextField,
} from '@mui/material';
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
  type VisitorList,
} from './api.js';
import {DataTable} from './data_table.js';
import {PageHeading} from './page_heading.js';

/** The visitors in the period of the URL, or the error if the delivery server does not accept the period. Both are empty before the operator enters a period. */
interface VisitorsData {
  list?: VisitorList;
  error?: InvalidValueError;
}

/** Requests the visitors in the period of the URL. */
export async function loadVisitors({
  request,
}: LoaderFunctionArgs): Promise<VisitorsData> {
  const {search} = new URL(request.url);
  if (!search) {
    return {};
  }
  try {
    return {list: await getJson<VisitorList>(`/api/visitors${search}`)};
  } catch (error) {
    if (error instanceof InvalidValueError) {
      return {error};
    }
    throw error;
  }
}

interface DateFieldProps {
  name: string;
  label: string;
  error: InvalidValueError | undefined;
}

/** An input for a day of the period, with the day in the URL. */
function DateField({name, label, error}: DateFieldProps) {
  const [query] = useSearchParams();
  const invalid = error?.field === name;
  return (
    <TextField
      type="date"
      name={name}
      label={label}
      defaultValue={query.get(name) ?? ''}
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

/** The page with the visitors who had events in a period. */
export function Visitors() {
  const {list, error} = useLoaderData<VisitorsData>();
  // The key gives the inputs the period of the URL when the operator goes back to another one.
  const {search} = useLocation();
  return (
    <>
      <PageHeading title="Visitors" />
      <Stack spacing={3}>
        <Stack
          key={search}
          component={Form}
          direction={{xs: 'column', sm: 'row'}}
          spacing={2}
          sx={{alignItems: 'start'}}
        >
          <DateField name="from" label="From" error={error} />
          <DateField name="to" label="To" error={error} />
          <Button type="submit" variant="contained" size="large">
            Show
          </Button>
        </Stack>
        {list && (
          <>
            <DataTable
              headers={['Visitor ID']}
              empty="No visitors had events in this period."
            >
              {list.visitor_ids.map(id => (
                <TableRow key={id}>
                  <TableCell>
                    <Link
                      component={RouterLink}
                      to={`/visitors/${encodeURIComponent(id)}`}
                    >
                      {id}
                    </Link>
                  </TableCell>
                </TableRow>
              ))}
            </DataTable>
            <NextPage query={list.next} />
          </>
        )}
      </Stack>
    </>
  );
}

/** Requests the events of the visitor of the URL. */
export function loadEvents({
  params,
  request,
}: LoaderFunctionArgs): Promise<EventList> {
  const {search} = new URL(request.url);
  return getJson(`/api/visitors/${encodeURIComponent(params.id!)}${search}`);
}

/** The page with the events of a visitor. */
export function VisitorEvents() {
  const {id} = useParams();
  const {events, next} = useLoaderData<EventList>();
  return (
    <>
      <PageHeading title={id!} />
      <Stack spacing={3}>
        <DataTable
          headers={[
            'Occurred at',
            'Event name',
            'URL',
            'Event parameters',
            'Received at',
          ]}
          empty="No events are recorded."
        >
          {events.map(event => (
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
              <TableCell sx={{whiteSpace: 'nowrap'}}>
                {event.received_at}
              </TableCell>
            </TableRow>
          ))}
        </DataTable>
        <NextPage query={next} />
      </Stack>
    </>
  );
}
