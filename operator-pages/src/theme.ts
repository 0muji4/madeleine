import {colors, createTheme} from '@mui/material';

/** The theme of the operator pages. The colors are the standard ones of Material UI. */
export const theme = createTheme({
  typography: {
    // The fonts of the operator's device need no download, and include Japanese.
    fontFamily: 'system-ui, sans-serif',
    button: {textTransform: 'none'},
  },
  components: {
    MuiOutlinedInput: {
      styleOverrides: {
        // Without this, an input that cannot change looks like the others.
        root: {'&.Mui-readOnly': {backgroundColor: colors.grey[100]}},
      },
    },
  },
});
