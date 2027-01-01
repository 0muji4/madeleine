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
import {DataTable, NumberCell} from './data_table.js';
import {PageHeading} from './page_heading.js';

/** The visitors in the period of the URL, or the error if the delivery server does not accept the period. */
interface VisitorsData {
  list?: VisitorList;
  error?: InvalidValueError;
}

/** Requests the visitors in the period of the URL. Without a period, the delivery server chooses one. */
export async function loadVisitors({
  request,
}: LoaderFunctionArgs): Promise<VisitorsData> {
  const {search} = new URL(request.url);
  try {
    return {list: await getJson<VisitorList>(`/api/visitors${search}`)};
  } catch (error) {
    if (error instanceof InvalidValueError) {
      return {error};
    }
    throw error;
  }
}

interface DateFieldProps extends VisitorsData {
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

/** The page with the visitors who had events in a period. */
export function Visitors() {
  const {list, error} = useLoaderData<VisitorsData>();
  // The key gives the inputs the period of the new list when the operator opens another one.
  const {key} = useLocation();
  return (
    <>
      <PageHeading title="Visitors" />
      <Stack spacing={3}>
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
              headers={['Visitor ID', 'Last event at']}
              numberHeaders={['Events']}
              empty="No visitors had events in this period."
            >
              {list.visitors.map(({id, events, last_event_at}) => (
                <TableRow key={id}>
                  <TableCell>
                    <Link
                      component={RouterLink}
                      to={`/visitors/${encodeURIComponent(id)}`}
                    >
                      {id}
                    </Link>
                  </TableCell>
                  <TableCell sx={{whiteSpace: 'nowrap'}}>
                    {last_event_at}
                  </TableCell>
                  <NumberCell value={events} />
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
