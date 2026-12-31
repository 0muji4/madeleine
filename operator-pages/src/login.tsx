import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Stack,
  Typography,
} from '@mui/material';
import {useState} from 'react';
import {explain, logIn, register} from './passkey.js';

interface PasskeyCardProps {
  title: string;
  description: string;
  buttonLabel: string;
  /** Uses the passkey and opens the next page. */
  onUse: () => Promise<void>;
}

/** A page with one button that uses a passkey. */
function PasskeyCard({
  title,
  description,
  buttonLabel,
  onUse,
}: PasskeyCardProps) {
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const handleClick = async () => {
    setMessage('');
    setBusy(true);
    try {
      await onUse();
    } catch (error) {
      setMessage(explain(error));
      setBusy(false);
    }
  };
  return (
    <Box
      component="main"
      sx={{display: 'grid', placeItems: 'center', minHeight: '100vh', p: 2}}
    >
      <title>{`${title} – Madeleine`}</title>
      <Card variant="outlined" sx={{width: '100%', maxWidth: 400}}>
        <CardContent sx={{p: 4}}>
          <Stack spacing={3}>
            <Typography sx={{color: 'text.secondary'}}>Madeleine</Typography>
            <Typography variant="h5" component="h1">
              {title}
            </Typography>
            <Typography sx={{color: 'text.secondary'}}>
              {description}
            </Typography>
            <Button
              variant="contained"
              size="large"
              loading={busy}
              onClick={handleClick}
            >
              {buttonLabel}
            </Button>
            {message && <Alert severity="error">{message}</Alert>}
          </Stack>
        </CardContent>
      </Card>
    </Box>
  );
}

/** The login screen, which appears in place of the page that the operator opened. */
export function Login() {
  return (
    <PasskeyCard
      title="Log in"
      description="Use the fingerprint, the face or the screen lock of your device."
      buttonLabel="Log in with a passkey"
      onUse={async () => {
        await logIn();
        // The delivery server still draws some of the pages, so load the page again from it.
        location.reload();
      }}
    />
  );
}

/** The page for registering a passkey. */
export function Register() {
  return (
    <PasskeyCard
      title="Register a passkey"
      description="With a passkey, you log in to the operator pages with your fingerprint, your face or the screen lock of your device."
      buttonLabel="Register a passkey"
      onUse={async () => {
        await register();
        location.replace('/');
      }}
    />
  );
}
