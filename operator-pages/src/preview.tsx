import {
  Box,
  Card,
  CardContent,
  CardHeader,
  ToggleButton,
  ToggleButtonGroup,
} from '@mui/material';
import {useEffect, useRef, useState} from 'react';

/** The values that the script of the page in the frame draws. */
interface PopupContent {
  headline: string;
  body: string;
  imageUrl: string;
  buttonLabel: string;
  buttonUrl: string;
  buttonColor: string;
}

/**
 * The widths of the screens on which the preview shows the popup.
 * The CSS of a popup makes it narrower than 480 pixels only on a screen narrower than 534 pixels, so 640 pixels show it as a computer does.
 */
const screens = {computer: 640, smartphone: 390};

type Screen = keyof typeof screens;

/** Shows the popup with content, which the code of the SDK draws in a frame as wide as the chosen screen. */
export function Preview({content}: {content: PopupContent}) {
  const [screen, setScreen] = useState<Screen>('smartphone');
  const [availableWidth, setAvailableWidth] = useState(screens.smartphone);
  const box = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLIFrameElement>(null);

  const send = () =>
    frame.current!.contentWindow!.postMessage(content, location.origin);
  // Drawing the popup again only when its content changes keeps the image from flickering while the operator changes the other inputs.
  useEffect(send, Object.values(content));

  useEffect(() => {
    const observer = new ResizeObserver(([entry]) =>
      setAvailableWidth(entry.contentRect.width),
    );
    observer.observe(box.current!);
    return () => observer.disconnect();
  }, []);

  const width = screens[screen];
  const scale = Math.min(1, availableWidth / width);
  return (
    <Card variant="outlined">
      <CardHeader
        title="Preview"
        slotProps={{title: {variant: 'h6', component: 'h2'}}}
        action={
          <ToggleButtonGroup
            exclusive
            size="small"
            aria-label="Screen"
            value={screen}
            // The value is null when the operator clicks the chosen button.
            onChange={(_, value: Screen | null) => value && setScreen(value)}
          >
            <ToggleButton value="smartphone">Smartphone</ToggleButton>
            <ToggleButton value="computer">Computer</ToggleButton>
          </ToggleButtonGroup>
        }
      />
      <CardContent>
        <Box
          ref={box}
          sx={{
            height: {xs: 480, lg: 'calc(100vh - 300px)'},
            minHeight: 360,
            maxHeight: 640,
            overflow: 'hidden',
            // The page in the frame has the same color, the one of a white page behind the backdrop of a popup.
            bgcolor: '#808080',
            borderRadius: 1,
          }}
        >
          <Box
            component="iframe"
            ref={frame}
            src="/popups/preview"
            title="Preview"
            onLoad={send}
            sx={{
              display: 'block',
              border: 0,
              mx: scale === 1 ? 'auto' : 0,
              transform: `scale(${scale})`,
              transformOrigin: '0 0',
            }}
            style={{width, height: `${100 / scale}%`}}
          />
        </Box>
      </CardContent>
    </Card>
  );
}
