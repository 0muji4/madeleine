import {
  Alert,
  Link,
  Stack,
  TableCell,
  TableRow,
  Typography,
} from '@mui/material';
import {Link as RouterLink, useLoaderData, useParams} from 'react-router';
import type {PopupResults} from './api.js';
import {DataTable, NumberCell} from './data_table.js';
import {PageHeading} from './page_heading.js';

/** The page with the conversion rates of a popup. */
export function Results() {
  const {id} = useParams();
  const results = useLoaderData<PopupResults>();
  const days = results.conversion_window_days;
  const hasConversions = results.conversion_event_name !== '';
  return (
    <>
      <PageHeading title={`Results: ${results.headline}`} />
      <Stack spacing={2}>
        {results.control_share && (
          <Alert severity="warning">
            The treatment group has {results.treatment_share} of the users and
            the control group {results.control_share}, although both are chosen
            at the same percentage. Find the cause, such as an SDK that fails to
            count one of the groups, before you use the verdict.
          </Alert>
        )}
        {results.verdict && (
          <Typography>
            <strong>Verdict: {results.verdict}.</strong>
          </Typography>
        )}
        {results.verdict_at && (
          <Typography>
            The verdict appears at {results.verdict_at}, when the delivery
            period, the conversion window and the 72 hours in which late events
            arrive have passed.
          </Typography>
        )}
        <Typography>
          The table counts the users who matched the delivery conditions during
          the delivery period.
        </Typography>
        {hasConversions ? (
          <Typography>
            Conversion event: {results.conversion_event_name} within {days}{' '}
            {days === 1 ? 'day' : 'days'} after matching the delivery conditions
          </Typography>
        ) : (
          <Typography>
            The popup has no conversion event. Register one on the{' '}
            <Link component={RouterLink} to={`/popups/${id}`}>
              edit page
            </Link>{' '}
            to see conversion rates.
          </Typography>
        )}
        <DataTable
          headers={['Group']}
          numberHeaders={[
            'Users who matched the delivery conditions',
            ...(hasConversions
              ? ['Users who converted', 'Conversion rate']
              : []),
          ]}
        >
          {results.groups.map(group => (
            <TableRow key={group.name}>
              <TableCell>{group.name}</TableCell>
              <NumberCell value={group.users} />
              {hasConversions && (
                <>
                  <NumberCell value={group.converted} />
                  <TableCell align="right">{group.rate}</TableCell>
                </>
              )}
            </TableRow>
          ))}
        </DataTable>
        {results.difference && (
          <Typography>Difference: {results.difference}.</Typography>
        )}
      </Stack>
    </>
  );
}
