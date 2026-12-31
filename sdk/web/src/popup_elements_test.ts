import {create} from '@bufbuild/protobuf';
import {describe, expect, it} from 'vitest';

import {PopupSchema} from './gen/madeleine/v1/collect_pb.js';
import {createPopupElements, labelColor} from './popup_elements.js';

describe('the button of a popup', () => {
  it.each([
    {
      name: 'the color of the popup',
      buttonColor: '#ffd400',
      background: '#ffd400',
      label: '#000000',
    },
    {
      name: 'the color of the template without one',
      buttonColor: '',
      background: '#c8352b',
      label: '#ffffff',
    },
  ])('has $name', ({buttonColor, background, label}) => {
    const {action} = createPopupElements(create(PopupSchema, {buttonColor}));

    expect(action.style.backgroundColor).toBe(background);
    expect(action.style.color).toBe(label);
  });
});

describe('labelColor', () => {
  it.each([
    {color: '#c8352b', want: '#ffffff'},
    {color: '#1f3a93', want: '#ffffff'},
    {color: '#000000', want: '#ffffff'},
    // The contrast ratios of these grays with white and with black are the closest to each other.
    {color: '#757575', want: '#ffffff'},
    {color: '#767676', want: '#000000'},
    {color: '#ffd400', want: '#000000'},
    {color: '#ffffff', want: '#000000'},
  ])('returns $want for $color', ({color, want}) => {
    expect(labelColor(color)).toBe(want);
  });
});
