import {Stack, Typography} from '@mui/material';
import type {ReactNode} from 'react';

interface PageHeadingProps {
  title: string;
  /** What the page shows to the right of the heading. */
  children?: ReactNode;
}

/** The heading of a page, which is also the title of the tab of the browser. */
export function PageHeading({title, children}: PageHeadingProps) {
  return (
    <>
      <title>{`${title} – Madeleine`}</title>
      <Stack
        direction="row"
        spacing={2}
        useFlexGap
        sx={{
          flexWrap: 'wrap',
          justifyContent: 'space-between',
          alignItems: 'center',
          mb: 3,
        }}
      >
        <Typography
          variant="h5"
          component="h1"
          sx={{overflowWrap: 'anywhere', minWidth: 0}}
        >
          {title}
        </Typography>
        {children}
      </Stack>
    </>
  );
}
