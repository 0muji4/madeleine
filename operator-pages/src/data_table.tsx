import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
} from '@mui/material';
import {Children, type ReactNode} from 'react';

interface DataTableProps {
  /** The headers of the columns with text. */
  headers: string[];
  /** The headers of the columns with numbers, which are to the right of the others. */
  numberHeaders?: string[];
  /** What the table says when it has no rows. */
  empty?: string;
  /** The rows. */
  children: ReactNode;
}

/** A table that scrolls sideways when it is wider than the screen. */
export function DataTable({
  headers,
  numberHeaders = [],
  empty,
  children,
}: DataTableProps) {
  return (
    <TableContainer component={Paper} variant="outlined">
      <Table sx={{'& .MuiTableCell-root': {px: {xs: 1, sm: 2}}}}>
        <TableHead>
          <TableRow>
            {headers.map(header => (
              <TableCell key={header}>{header}</TableCell>
            ))}
            {numberHeaders.map(header => (
              <TableCell key={header} align="right">
                {header}
              </TableCell>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {children}
          {Children.count(children) === 0 && (
            <TableRow>
              <TableCell colSpan={headers.length + numberHeaders.length}>
                {empty}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </TableContainer>
  );
}

/** A cell with a number. */
export function NumberCell({value}: {value: number}) {
  return <TableCell align="right">{value.toLocaleString('en')}</TableCell>;
}
