import {SvgIcon, type SvgIconProps} from '@mui/material';

/** The logo in icon.svg, in the color of the text around it. It is not an img element, because some versions of Safari ignore the dark mode of SVG images (https://bugs.webkit.org/show_bug.cgi?id=199134). */
export function Logo(props: SvgIconProps) {
  return (
    <SvgIcon viewBox="0 0 100 100" {...props}>
      <path
        fillRule="evenodd"
        d="M50 1.7C53.4 1.7 56 3.3 58.1 5.1C59.3 6.2 60.3 6.9 62.1 6.7C64.2 6.5 66.2 6.5 68.1 7.1A16 16 0 0 0 86.2 30.4C86.4 31.9 86.5 33.4 86.5 34.9C86.5 51 74 74 64.5 90.5C61.6 95.6 57 98.3 50 98.3C43 98.3 38.4 95.6 35.5 90.5C26 74 13.5 51 13.5 34.9C13.5 27 16 21.7 21.1 19.1C22.9 18.2 23.7 17.4 24.5 15.1C26.6 9.3 30.8 6 37.9 6.7C39.7 6.9 40.7 6.2 41.9 5.1C44 3.3 46.6 1.7 50 1.7ZM33.3 24.2Q35.3 52.3 39.3 80.5A3.2 3.2 0 0 0 45.7 79.5Q41.7 51.7 39.7 23.8A3.2 3.2 0 0 0 33.3 24.2ZM60.3 23.8Q58.3 51.7 54.3 79.5A3.2 3.2 0 0 0 60.7 80.5Q64.7 52.3 66.7 24.2A3.2 3.2 0 0 0 60.3 23.8Z"
      />
    </SvgIcon>
  );
}
