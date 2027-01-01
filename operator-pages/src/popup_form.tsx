import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  CardHeader,
  FormControlLabel,
  FormHelperText,
  InputAdornment,
  MenuItem,
  Radio,
  RadioGroup,
  Stack,
  TextField,
  type TextFieldProps,
  Typography,
} from '@mui/material';
import {type ReactNode, type SubmitEvent, useEffect, useState} from 'react';
import {useLoaderData, useNavigate, useParams} from 'react-router';
import {
  InvalidValueError,
  type Popup,
  type PopupFormData,
  savePopup,
  uploadImage,
} from './api.js';
import {AudienceInputs, pathMatches} from './audience.js';
import {FileButton} from './file_button.js';
import {Preview} from './preview.js';

/** The color of the button in the template, which the SDK uses for a popup without button_color. */
const templateButtonColor = '#ffd400';

/** The names of the string values of a popup. */
type TextFieldName = {
  [Name in keyof Popup]: Popup[Name] extends string ? Name : never;
}[keyof Popup];

function Section({title, children}: {title: string; children: ReactNode}) {
  return (
    <Card variant="outlined">
      <CardHeader
        title={title}
        slotProps={{title: {variant: 'h6', component: 'h2'}}}
      />
      <CardContent>
        <Stack spacing={2.5}>{children}</Stack>
      </CardContent>
    </Card>
  );
}

/** Two inputs side by side, and one above the other on a narrow screen. */
function Pair({children}: {children: ReactNode}) {
  return (
    <Stack direction={{xs: 'column', sm: 'row'}} spacing={2}>
      {children}
    </Stack>
  );
}

function Note({children}: {children: ReactNode}) {
  return (
    <Typography variant="body2" sx={{color: 'text.secondary'}}>
      {children}
    </Typography>
  );
}

/** An image that the operator chose, with the URL by which the browser shows it before the operator saves the popup. */
interface ChosenImage {
  file: File;
  url: string;
}

interface ImageButtonsProps {
  /** The description of the image of the popup, or undefined if there is none. */
  image: string | undefined;
  disabled: boolean;
  onChoose: (file: File) => void;
  onRemove: () => void;
}

/** The buttons for choosing an image file and for removing the image. */
function ImageButtons({
  image,
  disabled,
  onChoose,
  onRemove,
}: ImageButtonsProps) {
  return (
    <Stack
      direction="row"
      spacing={1}
      useFlexGap
      sx={{alignItems: 'center', flexWrap: 'wrap'}}
    >
      <FileButton
        id="image"
        accept="image/jpeg,image/png,image/webp,image/gif"
        disabled={disabled}
        onChoose={onChoose}
      >
        {image ? 'Choose another image' : 'Choose an image'}
      </FileButton>
      {image && (
        <>
          <Typography variant="body2" sx={{overflowWrap: 'anywhere'}}>
            {image}
          </Typography>
          <Button color="inherit" onClick={onRemove}>
            Remove the image
          </Button>
        </>
      )}
    </Stack>
  );
}

/** Returns the URL of the image in the preview, which is empty if there is none or the delivery server does not accept image_url. */
function previewImageUrl(popup: Popup, chosen: ChosenImage | undefined) {
  if (chosen) {
    return chosen.url;
  }
  if (popup.image_hash) {
    return `/madeleine/images/${popup.image_hash}`;
  }
  const url = popup.image_url.trim();
  return /^https:\/\//i.test(url) ? url : '';
}

/** Returns what the choice between comparing the effect and delivering to every user means for the users. */
function comparisonNote(popup: Popup, locked: boolean) {
  if (locked) {
    return 'This choice and the percentage cannot change after the delivery starts, because changing them after seeing the results makes wrong conclusions more frequent. To deliver the popup to every user, or to compare it at another percentage, register a new popup with the same content.';
  }
  if (!popup.compares) {
    return 'Every user who matches the delivery conditions is shown the popup, so there is no group to compare them with.';
  }
  const percent = Number(popup.treatment_percent);
  if (!Number.isInteger(percent) || percent < 1 || percent > 50) {
    return 'This percentage of the users who match the delivery conditions is in the treatment group, which is shown the popup. Their behavior is compared with a control group of the same size, which is not shown it.';
  }
  const rest = 100 - 2 * percent;
  return `Of the users who match the delivery conditions, ${percent}% are in the treatment group, which is shown the popup, and ${percent}% are in the control group, which is not shown it. ${
    rest
      ? `The other ${rest}% do not take part in the comparison, and can be shown other popups.`
      : 'Every user takes part in the comparison.'
  }`;
}

/** The page for registering a popup, and for changing the popup whose ID is in the URL. */
export function PopupForm() {
  const {id} = useParams();
  const loaded = useLoaderData<PopupFormData>();
  const [popup, setPopup] = useState(loaded.popup);
  const [chosen, setChosen] = useState<ChosenImage>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<Error>();
  const navigate = useNavigate();
  const invalid = error instanceof InvalidValueError ? error : undefined;
  // The input for the percentage is absent from the form for a popup that is delivered to every user.
  const shownAtInput =
    invalid && (invalid.field !== 'treatment_percent' || popup.compares);

  useEffect(() => {
    if (invalid) {
      const input = document.getElementById(invalid.field);
      // Focusing an input alone can leave it behind the bar with the button.
      input?.scrollIntoView({block: 'center'});
      input?.focus({preventScroll: true});
    }
  }, [invalid]);
  useEffect(() => () => URL.revokeObjectURL(chosen?.url ?? ''), [chosen]);

  const set = (change: Partial<Popup>) => {
    setPopup({...popup, ...change});
    setError(undefined);
  };
  const chooseImage = (file: File | undefined) => {
    setChosen(file && {file, url: URL.createObjectURL(file)});
    set({image_hash: ''});
  };
  const save = async (event: SubmitEvent) => {
    event.preventDefault();
    setSaving(true);
    setError(undefined);
    try {
      const image_hash = chosen
        ? await uploadImage(chosen.file)
        : popup.image_hash;
      await savePopup({...popup, image_hash}, id);
      await navigate('/popups');
    } catch (error) {
      setError(error as Error);
      setSaving(false);
    }
  };

  /** Returns the input for the value name of the popup, with the reason if the delivery server rejected the value. */
  const text = (
    name: TextFieldName,
    label: string,
    {helperText, ...props}: TextFieldProps = {},
  ) => (
    <TextField
      fullWidth
      id={name}
      label={label}
      value={popup[name]}
      onChange={event => set({[name]: event.target.value})}
      error={invalid?.field === name}
      helperText={invalid?.field === name ? invalid.message : helperText}
      {...props}
    />
  );
  const time = {
    type: 'datetime-local',
    required: true,
    slotProps: {
      input: {readOnly: loaded.period_locked},
      inputLabel: {shrink: true},
    },
  };

  const image =
    chosen?.file.name ?? (popup.image_hash ? 'Uploaded image' : undefined);
  const title = id ? 'Edit popup' : 'Register a popup';
  return (
    // The delivery server checks the values, so that every reason appears in the same way.
    <Stack component="form" noValidate spacing={3} onSubmit={save}>
      <title>{`${title} – Madeleine`}</title>
      <Box
        sx={{
          position: 'sticky',
          // Below the menu, which has two rows on a narrow screen.
          top: {xs: 96, md: 64},
          zIndex: 2,
          bgcolor: 'background.default',
          py: 1.5,
          borderBottom: 1,
          borderColor: 'divider',
        }}
      >
        <Stack
          direction="row"
          sx={{justifyContent: 'space-between', alignItems: 'center'}}
        >
          <Typography variant="h5" component="h1">
            {title}
          </Typography>
          <Button type="submit" variant="contained" loading={saving}>
            {id ? 'Save' : 'Register'}
          </Button>
        </Stack>
        {error && !shownAtInput && (
          <Alert severity="error" sx={{mt: 1.5}}>
            {error.message}
          </Alert>
        )}
      </Box>
      <Box
        sx={{
          display: 'grid',
          gridTemplateColumns: {
            xs: 'minmax(0, 1fr)',
            lg: 'minmax(0, 1fr) 440px',
          },
          gap: 3,
          alignItems: 'start',
        }}
      >
        <Stack spacing={3}>
          <Section title="Content">
            {text('headline', 'Headline', {required: true})}
            {text('body', 'Body', {multiline: true, minRows: 2})}
            <Stack spacing={1.5}>
              <ImageButtons
                image={image}
                disabled={popup.image_url !== ''}
                onChoose={chooseImage}
                onRemove={() => chooseImage(undefined)}
              />
              <FormHelperText error={invalid?.field === 'image'}>
                {invalid?.field === 'image'
                  ? invalid.message
                  : 'JPEG, PNG, WebP or GIF, up to 960 pixels wide and 200KB'}
              </FormHelperText>
              {text('image_url', 'Or image URL', {
                placeholder: 'https://',
                disabled: image !== undefined,
              })}
            </Stack>
            <Pair>
              {text('button_label', 'Button label', {required: true})}
              {text('button_url', 'Button URL', {
                required: true,
                placeholder: '/sale',
              })}
            </Pair>
            <Stack direction="row" spacing={2} sx={{alignItems: 'center'}}>
              {text('button_color', 'Button color', {
                type: 'color',
                fullWidth: false,
                sx: {width: 140},
                // An input for a color cannot be empty.
                value: popup.button_color || templateButtonColor,
              })}
              {popup.button_color && (
                <Button color="inherit" onClick={() => set({button_color: ''})}>
                  Use the color of the template
                </Button>
              )}
            </Stack>
          </Section>
          <Section title="Where and when to show">
            <Note>
              Fill in at least one of the website, the iOS app and the Android
              app.
            </Note>
            <Pair>
              {text('path', 'Website: target page path', {
                placeholder: '/items/',
              })}
              {text('path_match', 'Match', {
                select: true,
                sx: {width: {sm: 200}},
                children: Object.entries(pathMatches).map(([value, name]) => (
                  <MenuItem key={value} value={value}>
                    {name}
                  </MenuItem>
                )),
              })}
            </Pair>
            <Pair>
              {text('ios_screen', 'iOS app: screen name', {
                placeholder: 'HomeViewController',
              })}
              {text('android_screen', 'Android app: screen name', {
                placeholder: 'HomeActivity',
              })}
            </Pair>
            <Pair>
              {text('starts_at', 'Delivery period start', time)}
              {text('ends_at', 'Delivery period end', time)}
            </Pair>
            {loaded.period_locked && (
              <Note>
                The delivery period cannot change after the verdict appears,
                because extending it after seeing the verdict makes the verdict
                wrong more often.
              </Note>
            )}
            <RadioGroup
              aria-label="Showing again"
              value={popup.shows_again ? 'again' : 'once'}
              onChange={event =>
                set({shows_again: event.target.value === 'again'})
              }
            >
              <FormControlLabel
                value="once"
                control={<Radio />}
                label="Show to the same user only once"
              />
              <FormControlLabel
                value="again"
                control={<Radio />}
                label="Show again"
              />
            </RadioGroup>
            {popup.shows_again &&
              text('redisplay_days', 'Days after the last display', {
                type: 'number',
                required: true,
                sx: {maxWidth: 320},
              })}
            {text('priority', 'Priority', {
              select: true,
              sx: {maxWidth: 160},
              children: ['High', 'Medium', 'Low'].map(name => (
                <MenuItem key={name} value={name}>
                  {name}
                </MenuItem>
              )),
            })}
          </Section>
          <Section title="Audience">
            <AudienceInputs
              audience={popup.audience}
              onChange={audience => set({audience})}
              invalid={invalid}
              propertyNames={loaded.property_names}
              countriesUnavailable={loaded.countries_unavailable}
            />
          </Section>
          <Section title="Measurement">
            <RadioGroup
              aria-label="Comparing the effect"
              value={popup.compares ? 'compare' : 'everyone'}
              onChange={event =>
                set({compares: event.target.value === 'compare'})
              }
            >
              <FormControlLabel
                value="compare"
                control={<Radio />}
                label="Compare the effect"
                disabled={loaded.comparison_locked}
              />
              <FormControlLabel
                value="everyone"
                control={<Radio />}
                label="Deliver to every user"
                disabled={loaded.comparison_locked}
              />
            </RadioGroup>
            {popup.compares &&
              text('treatment_percent', 'Treatment group', {
                type: 'number',
                required: true,
                sx: {maxWidth: 320},
                slotProps: {
                  input: {
                    readOnly: loaded.comparison_locked,
                    endAdornment: (
                      <InputAdornment position="end">%</InputAdornment>
                    ),
                  },
                  htmlInput: {min: 1, max: 50},
                },
              })}
            <Note>{comparisonNote(popup, loaded.comparison_locked)}</Note>
            <Pair>
              {text('conversion_event_name', 'Conversion event', {
                placeholder: 'purchase',
                slotProps: {input: {readOnly: loaded.conversion_locked}},
              })}
              {text('conversion_window_days', 'Conversion window', {
                type: 'number',
                sx: {width: {sm: 260}},
                slotProps: {
                  input: {
                    readOnly: loaded.conversion_locked,
                    endAdornment: (
                      <InputAdornment position="end">days</InputAdornment>
                    ),
                  },
                  htmlInput: {min: 1, max: 30},
                },
              })}
            </Pair>
            <Note>
              {loaded.conversion_locked
                ? 'The conversion event and the conversion window cannot change after the delivery of a popup whose effect is compared starts, because choosing them after seeing the results makes the verdict wrong more often.'
                : 'The event that the popup encourages. The results page shows the ratio of the users who cause it within these days after they match the delivery conditions.'}
            </Note>
          </Section>
        </Stack>
        <Box sx={{position: {lg: 'sticky'}, top: 150}}>
          <Preview
            content={{
              headline: popup.headline.trim(),
              body: popup.body.trim(),
              imageUrl: previewImageUrl(popup, chosen),
              buttonLabel: popup.button_label.trim(),
              buttonUrl: popup.button_url.trim(),
              buttonColor: popup.button_color,
            }}
          />
        </Box>
      </Box>
    </Stack>
  );
}
