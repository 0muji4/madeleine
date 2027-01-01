import {
  Alert,
  Box,
  Button,
  Stack,
  TableCell,
  TableRow,
  Typography,
} from '@mui/material';
import {useState} from 'react';
import {type ImportResult, importUserProperties} from './api.js';
import {DataTable} from './data_table.js';
import {FileButton} from './file_button.js';
import {PageHeading} from './page_heading.js';

const example = `user_id,rank,points
u-1001,gold,1200
u-2002,silver,300`;

const countRows = (rows: number) =>
  `${rows.toLocaleString('en')} ${rows === 1 ? 'row was' : 'rows were'}`;

/** What the import of a file did. */
function Result({result}: {result: ImportResult}) {
  const {message, imported, rejected, rows} = result;
  return (
    <>
      {message && <Alert severity="error">{message}</Alert>}
      <Alert severity={message || rejected > 0 ? 'info' : 'success'}>
        {countRows(imported)} imported.
      </Alert>
      {rejected > 0 && (
        <>
          <Alert severity="warning">
            {countRows(rejected)} not imported. Correct the file and upload it
            again.
            {rejected > rows.length &&
              ` The table shows the first ${rows.length.toLocaleString('en')}.`}
          </Alert>
          <DataTable headers={['Line', 'Reason']}>
            {rows.map(({line, reason}) => (
              <TableRow key={line}>
                <TableCell>{line}</TableCell>
                <TableCell>{reason}</TableCell>
              </TableRow>
            ))}
          </DataTable>
        </>
      )}
    </>
  );
}

/** The page for importing user properties from a CSV file. */
export function UserProperties() {
  const [file, setFile] = useState<File>();
  const [importing, setImporting] = useState(false);
  const [result, setResult] = useState<ImportResult>();
  const [error, setError] = useState('');
  const importFile = async (chosen: File) => {
    setImporting(true);
    setResult(undefined);
    setError('');
    try {
      setResult(await importUserProperties(chosen));
    } catch (error) {
      setError((error as Error).message);
    }
    setImporting(false);
    // Browsers cannot send the file again after the operator corrects it, so the operator chooses it again.
    setFile(undefined);
  };
  return (
    <>
      <PageHeading title="Import user properties" />
      <Stack spacing={3} sx={{maxWidth: 'md'}}>
        <Stack
          direction="row"
          spacing={2}
          useFlexGap
          sx={{alignItems: 'center', flexWrap: 'wrap'}}
        >
          <FileButton
            accept=".csv,text/csv"
            disabled={importing}
            onChoose={setFile}
          >
            Choose a CSV file
          </FileButton>
          <Typography sx={{overflowWrap: 'anywhere'}}>
            {file ? file.name : 'UTF-8, up to 100 MB'}
          </Typography>
          <Button
            variant="contained"
            disabled={!file}
            loading={importing}
            onClick={() => importFile(file!)}
          >
            Import
          </Button>
        </Stack>
        {error && <Alert severity="error">{error}</Alert>}
        {result && <Result result={result} />}
        <Typography>
          The first row has the names of the columns. The first column has the
          user IDs, and the other columns have the values of the user properties
          with those names. For example:
        </Typography>
        <Box
          component="pre"
          sx={{m: 0, p: 2, overflowX: 'auto', bgcolor: 'action.hover'}}
        >
          {example}
        </Box>
        <Typography>
          A cell with only an integer or a decimal, such as 1200 or 12.5, is a
          number. A time with a UTC offset, such as 2026-12-01T09:00:00+09:00,
          is a time. Any other cell is a string. An empty cell does not change
          the value.
        </Typography>
      </Stack>
    </>
  );
}
