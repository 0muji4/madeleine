import {createTheme} from '@mui/material';

/** The theme of the operator pages. The colors are the standard ones of Material UI, light or dark as in the settings of the operator's device. */
export const theme = createTheme({
  cssVariables: true,
  colorSchemes: {dark: true},
  typography: {
    // The fonts of the operator's device need no download, and include Japanese.
    fontFamily: 'system-ui, sans-serif',
    button: {textTransform: 'none'},
  },
  components: {
    MuiOutlinedInput: {
      styleOverrides: {
        // Without this, an input that cannot change looks like the others.
        root: ({theme}) => ({
          '&.Mui-readOnly': {
            backgroundColor: theme.vars!.palette.action.hover,
          },
        }),
      },
    },
  },
});
