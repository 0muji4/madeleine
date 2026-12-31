import {
  AppBar,
  Box,
  Button,
  Container,
  Menu,
  MenuItem,
  Tab,
  Tabs,
  Toolbar,
  Typography,
} from '@mui/material';
import {useState} from 'react';
import {Link, Outlet, useLoaderData, useLocation} from 'react-router';
import {type Operator, post} from './api.js';

/** The button with the operator's name, and the menu that it opens. */
function OperatorMenu({name}: Operator) {
  const [button, setButton] = useState<HTMLElement | null>(null);
  const logOut = async () => {
    await post('/logout', {});
    location.assign('/');
  };
  return (
    <>
      <Button
        color="inherit"
        endIcon={<span aria-hidden>▾</span>}
        aria-haspopup="menu"
        aria-expanded={button !== null}
        onClick={event => setButton(event.currentTarget)}
      >
        {name}
      </Button>
      <Menu
        anchorEl={button}
        open={button !== null}
        onClose={() => setButton(null)}
      >
        <MenuItem component={Link} to="/register">
          Add a passkey
        </MenuItem>
        <MenuItem onClick={logOut}>Log out</MenuItem>
      </Menu>
    </>
  );
}

// Tabs give the look of a menu. Screen readers and the Tab key treat the links as links, because each opens a page.
const asList = {list: {role: undefined}};
const asLink = {role: undefined, 'aria-selected': undefined, tabIndex: 0};

/** The links to the pages. The delivery server draws the pages of the links with href. */
function Navigation() {
  const page = '/' + useLocation().pathname.split('/')[1];
  return (
    <Tabs
      component="nav"
      slotProps={asList}
      value={page}
      variant="scrollable"
      allowScrollButtonsMobile
      sx={{
        flexGrow: 1,
        minWidth: 0,
        alignSelf: 'end',
        // On a narrow screen, the links are in a row of their own.
        order: {xs: 1, md: 0},
        width: {xs: '100%', md: 'auto'},
        '& .MuiTab-root': {minWidth: 0, px: {xs: 1.25, md: 2}},
      }}
    >
      <Tab
        label="Popups"
        value="/popups"
        component={Link}
        to="/popups"
        {...asLink}
        aria-current={page === '/popups' ? 'page' : undefined}
      />
      <Tab {...asLink} label="Live view" component="a" href="/live" />
      <Tab {...asLink} label="Visitors" component="a" href="/visitors" />
      <Tab
        {...asLink}
        label="User properties"
        component="a"
        href="/user-properties"
      />
    </Tabs>
  );
}

/** The menu, and the page that the operator opened below it. */
export function Layout() {
  const operator = useLoaderData<Operator>();
  return (
    <>
      <AppBar
        position="sticky"
        elevation={0}
        color="inherit"
        sx={{borderBottom: 1, borderColor: 'divider'}}
      >
        <Toolbar sx={{flexWrap: {xs: 'wrap', md: 'nowrap'}}}>
          <Typography
            variant="h6"
            component="span"
            sx={{mr: 4, flexGrow: {xs: 1, md: 0}}}
          >
            Madeleine
          </Typography>
          <Navigation />
          <OperatorMenu name={operator.name} />
        </Toolbar>
      </AppBar>
      <Box component="main">
        <Container maxWidth="xl" sx={{py: 4}}>
          <Outlet />
        </Container>
      </Box>
    </>
  );
}
