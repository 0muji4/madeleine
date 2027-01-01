import {
  Alert,
  Box,
  Button,
  Checkbox,
  FormControlLabel,
  FormHelperText,
  Menu,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import {type ReactNode, useEffect, useState} from 'react';
import {
  type Audience,
  type Condition,
  describeAudience,
  InvalidValueError,
  type Parameter,
} from './api.js';

const listComparisons = {in: 'Is one of', not_in: 'Is none of'};
const numberComparisons = {
  at_least: 'At least',
  at_most: 'At most',
  greater_than: 'Greater than',
  less_than: 'Less than',
};
const dayComparisons = {
  days_at_least: 'N days or more since',
  days_less_than: 'Less than N days since',
};
const noValue = {no_value: 'Has no value'};

interface Item {
  name: string;
  /** The names of the comparisons. A new condition has the first one. */
  comparisons: Record<string, string>;
  placeholder?: string;
  helperText?: string;
}

/** The items of conditions, in the order of the menu. */
const items: Record<string, Item> = {
  behavior: {
    name: 'Number of events',
    comparisons: {at_least: 'At least', at_most: 'At most'},
  },
  first_use: {
    name: 'First-use time',
    comparisons: {from: 'At or after', before: 'Before', ...dayComparisons},
  },
  language: {
    name: 'Language',
    comparisons: listComparisons,
    placeholder: 'ja, en-US',
    helperText:
      'A language without a region, such as en, matches every region of that language.',
  },
  country: {
    name: 'Country',
    comparisons: listComparisons,
    placeholder: 'JP, US',
  },
  app_version: {
    name: 'App version',
    comparisons: {from: 'At or above', before: 'Before', ...noValue},
    placeholder: '3.2.0',
    helperText: 'The app version has no value on the website.',
  },
  user_property: {
    name: 'User property',
    comparisons: {
      ...listComparisons,
      ...numberComparisons,
      ...dayComparisons,
      ...noValue,
    },
    placeholder: 'free, trial',
  },
};

const parameterComparisons = {
  ...listComparisons,
  ...numberComparisons,
  is: 'Is true or false',
  ...noValue,
};

type ValueKind =
  'list' | 'number' | 'days' | 'time' | 'version' | 'boolean' | 'none';

/** Returns the kind of the value with which comparison compares item. The conditions on event parameters have no item. */
function valueKind(comparison: string, item?: string): ValueKind {
  if (comparison in listComparisons) {
    return 'list';
  }
  if (comparison in dayComparisons) {
    return 'days';
  }
  if (comparison === 'from' || comparison === 'before') {
    return item === 'app_version' ? 'version' : 'time';
  }
  if (comparison === 'is') {
    return 'boolean';
  }
  return comparison === 'no_value' ? 'none' : 'number';
}

/** Returns the change of a condition to comparison, which keeps the value only when the new comparison has the same kind of value. */
function changeComparison(from: string, comparison: string, item?: string) {
  const kind = valueKind(comparison, item);
  if (kind === valueKind(from, item)) {
    return {comparison};
  }
  const value = kind === 'boolean' ? 'true' : '';
  return {comparison, value, includes_no_value: false};
}

/** Returns the style of an input that is width pixels wide, and as wide as the page on a narrow screen. */
const wide = (width: number) => ({width: {xs: '100%', sm: width}});

/** Inputs side by side, and one above another on a narrow screen. */
function Inputs({children}: {children: ReactNode}) {
  return (
    <Stack
      direction={{xs: 'column', sm: 'row'}}
      spacing={1.5}
      useFlexGap
      sx={{alignItems: 'flex-start', flexWrap: {sm: 'wrap'}}}
    >
      {children}
    </Stack>
  );
}

interface ChoiceProps {
  label: string;
  value: string;
  /** The names of the options. */
  options: Record<string, string>;
  width: number;
  onChange: (value: string) => void;
}

function Choice({label, value, options, width, onChange}: ChoiceProps) {
  return (
    <TextField
      select
      size="small"
      label={label}
      value={value}
      onChange={event => onChange(event.target.value)}
      sx={wide(width)}
    >
      {Object.entries(options).map(([option, name]) => (
        <MenuItem key={option} value={option}>
          {name}
        </MenuItem>
      ))}
    </TextField>
  );
}

interface ValueInputProps {
  kind: ValueKind;
  value: string;
  includesNoValue: boolean;
  placeholder?: string;
  onChange: (change: {value?: string; includes_no_value?: boolean}) => void;
}

/** The input for the value of a condition. */
function ValueInput({
  kind,
  value,
  includesNoValue,
  placeholder,
  onChange,
}: ValueInputProps) {
  const common = {
    size: 'small',
    value,
    onChange: (event: {target: {value: string}}) =>
      onChange({value: event.target.value}),
  } as const;
  switch (kind) {
    case 'list':
      return (
        <>
          <TextField
            {...common}
            label="Values, separated by commas"
            placeholder={placeholder}
            sx={wide(260)}
          />
          <FormControlLabel
            control={
              <Checkbox
                size="small"
                checked={includesNoValue}
                onChange={event =>
                  onChange({includes_no_value: event.target.checked})
                }
              />
            }
            label="No value"
          />
        </>
      );
    case 'number':
      return (
        <TextField
          {...common}
          type="number"
          label="Number"
          slotProps={{htmlInput: {step: 'any'}}}
          sx={wide(130)}
        />
      );
    case 'days':
      return (
        <TextField
          {...common}
          type="number"
          label="N days"
          slotProps={{htmlInput: {min: 1}}}
          sx={wide(130)}
        />
      );
    case 'time':
      return (
        <TextField
          {...common}
          type="datetime-local"
          label="Time"
          slotProps={{inputLabel: {shrink: true}}}
          sx={wide(230)}
        />
      );
    case 'version':
      return (
        <TextField
          {...common}
          label="Version"
          placeholder={placeholder}
          sx={wide(130)}
        />
      );
    case 'boolean':
      return (
        <Choice
          label="Value"
          value={value}
          options={{true: 'True', false: 'False'}}
          width={110}
          onChange={chosen => onChange({value: chosen})}
        />
      );
    case 'none':
      return null;
  }
}

interface ParameterRowProps {
  parameter: Parameter;
  onChange: (parameter: Parameter) => void;
  onRemove: () => void;
}

/** The inputs of a condition on an event parameter. */
function ParameterRow({parameter, onChange, onRemove}: ParameterRowProps) {
  const {name, comparison} = parameter;
  const set = (change: Partial<Parameter>) =>
    onChange({...parameter, ...change});
  return (
    <Box sx={{pl: 2, borderLeft: 2, borderColor: 'divider'}}>
      <Inputs>
        <TextField
          size="small"
          label="Event parameter"
          placeholder="category"
          value={name}
          onChange={event => set({name: event.target.value})}
          sx={wide(160)}
        />
        <Choice
          label="Comparison"
          value={comparison}
          options={parameterComparisons}
          width={170}
          onChange={chosen => set(changeComparison(comparison, chosen))}
        />
        <ValueInput
          kind={valueKind(comparison)}
          value={parameter.value}
          includesNoValue={parameter.includes_no_value}
          placeholder="sneakers, sandals"
          onChange={set}
        />
        <Button
          color="inherit"
          aria-label={`Remove the event parameter ${name}`}
          onClick={onRemove}
        >
          Remove
        </Button>
      </Inputs>
    </Box>
  );
}

interface ConditionInputProps {
  condition: Condition;
  onChange: (change: Partial<Condition>) => void;
}

/** The inputs of a condition on behavior. */
function BehaviorInputs({condition, onChange}: ConditionInputProps) {
  const {event_name, path, parameters} = condition;
  return (
    <>
      <Inputs>
        <TextField
          size="small"
          label="Event name"
          placeholder="add_to_cart"
          value={event_name}
          disabled={path !== ''}
          onChange={event => onChange({event_name: event.target.value})}
          sx={wide(200)}
        />
        <TextField
          size="small"
          label="Or page view path"
          placeholder="/items/"
          value={path}
          disabled={event_name !== '' || parameters.length > 0}
          onChange={event => onChange({path: event.target.value})}
          sx={wide(200)}
        />
        {path && (
          <Choice
            label="Match"
            value={condition.path_match}
            options={pathMatches}
            width={150}
            onChange={chosen =>
              onChange({path_match: chosen as Condition['path_match']})
            }
          />
        )}
      </Inputs>
      <Inputs>
        <Choice
          label="Comparison"
          value={condition.comparison}
          options={items.behavior.comparisons}
          width={170}
          onChange={comparison => onChange({comparison})}
        />
        <TextField
          size="small"
          type="number"
          label="Times"
          slotProps={{
            htmlInput: {min: condition.comparison === 'at_most' ? 0 : 1},
          }}
          value={condition.times}
          onChange={event => onChange({times: event.target.value})}
          sx={wide(110)}
        />
        <TextField
          size="small"
          type="number"
          label="In the past days"
          helperText="Empty for this session"
          slotProps={{htmlInput: {min: 1, max: 30}}}
          value={condition.past_days}
          onChange={event => onChange({past_days: event.target.value})}
          sx={wide(170)}
        />
      </Inputs>
      {parameters.map((parameter, i) => (
        <ParameterRow
          key={i}
          parameter={parameter}
          onChange={changed =>
            onChange({parameters: parameters.with(i, changed)})
          }
          onRemove={() => onChange({parameters: parameters.toSpliced(i, 1)})}
        />
      ))}
      {path === '' && (
        <Box>
          <Button
            size="small"
            onClick={() =>
              onChange({parameters: [...parameters, newParameter]})
            }
          >
            Add an event parameter
          </Button>
        </Box>
      )}
    </>
  );
}

/** The names of the ways to match a path. */
export const pathMatches = {exact: 'Exact match', prefix: 'Prefix match'};

const newParameter: Parameter = {
  name: '',
  comparison: 'in',
  value: '',
  includes_no_value: false,
};

const newCondition = (item: string): Condition => ({
  item,
  comparison: Object.keys(items[item].comparisons)[0],
  event_name: '',
  path: '',
  path_match: 'exact',
  times: '',
  past_days: '',
  parameters: [],
  property_name: '',
  value: '',
  includes_no_value: false,
});

/** The inputs of a condition on an attribute of users. */
function AttributeInputs({
  condition,
  onChange,
  propertyNames,
}: ConditionInputProps & {propertyNames: string[]}) {
  const {item, comparison} = condition;
  const {comparisons, placeholder, helperText} = items[item];
  return (
    <>
      <Inputs>
        {item === 'user_property' && (
          <Choice
            label="Property"
            value={condition.property_name}
            options={Object.fromEntries(
              propertyNames.map(name => [name, name]),
            )}
            width={170}
            onChange={property_name => onChange({property_name})}
          />
        )}
        <Choice
          label="Comparison"
          value={comparison}
          options={comparisons}
          width={200}
          onChange={chosen =>
            onChange(changeComparison(comparison, chosen, item))
          }
        />
        <ValueInput
          kind={valueKind(comparison, item)}
          value={condition.value}
          includesNoValue={condition.includes_no_value}
          placeholder={placeholder}
          onChange={onChange}
        />
      </Inputs>
      {helperText && <FormHelperText>{helperText}</FormHelperText>}
      {item === 'user_property' && propertyNames.length === 0 && (
        <FormHelperText>
          The delivery server has no user properties to choose from.
        </FormHelperText>
      )}
    </>
  );
}

/** What the inputs of every place need besides its conditions. */
interface PlaceContext {
  propertyNames: string[];
  countriesUnavailable: boolean;
  /** Returns the reason why the delivery server rejects the value of field, or undefined if it does not. */
  reason: (field: string) => ReactNode;
}

interface PlaceProps extends PlaceContext {
  /** The name of the place in the reasons of the delivery server. */
  field: string;
  title: string;
  description?: string;
  conditions: Condition[];
  onChange: (conditions: Condition[]) => void;
}

/** The shared conditions, or the conditions of an "or" group. */
function Place({
  field,
  title,
  description,
  conditions,
  onChange,
  propertyNames,
  countriesUnavailable,
  reason,
}: PlaceProps) {
  const [button, setButton] = useState<HTMLElement | null>(null);
  const add = (item: string) => {
    setButton(null);
    onChange([...conditions, newCondition(item)]);
  };
  return (
    <Box
      id={field}
      tabIndex={-1}
      role="group"
      aria-label={title}
      sx={{border: 1, borderColor: 'divider', borderRadius: 1, p: 2}}
    >
      <Stack
        spacing={2}
        divider={<Box sx={{borderTop: 1, borderColor: 'divider'}} />}
      >
        <Box>
          <Typography variant="subtitle2" component="h3">
            {title}
          </Typography>
          {description && (
            <Typography variant="body2" sx={{color: 'text.secondary'}}>
              {description}
            </Typography>
          )}
          {reason(field)}
        </Box>
        {conditions.map((condition, i) => {
          const {item} = condition;
          const {name} = items[item];
          const set = (change: Partial<Condition>) =>
            onChange(conditions.with(i, {...condition, ...change}));
          return (
            <Stack
              key={i}
              id={`${field}.${i}`}
              tabIndex={-1}
              role="group"
              aria-label={name}
              spacing={1.5}
            >
              <Stack
                direction="row"
                sx={{justifyContent: 'space-between', alignItems: 'center'}}
              >
                <Typography variant="body2" sx={{fontWeight: 600}}>
                  {name}
                </Typography>
                <Button
                  size="small"
                  color="inherit"
                  aria-label={`Remove the condition on ${name}`}
                  onClick={() => onChange(conditions.toSpliced(i, 1))}
                >
                  Remove
                </Button>
              </Stack>
              {item === 'country' && countriesUnavailable && (
                <Alert severity="warning">
                  The delivery server has no database of countries, so the
                  country of every user has no value.
                </Alert>
              )}
              {item === 'behavior' ? (
                <BehaviorInputs condition={condition} onChange={set} />
              ) : (
                <AttributeInputs
                  condition={condition}
                  onChange={set}
                  propertyNames={propertyNames}
                />
              )}
              {reason(`${field}.${i}`)}
            </Stack>
          );
        })}
        <Box>
          <Button
            size="small"
            aria-haspopup="menu"
            onClick={event => setButton(event.currentTarget)}
          >
            Add a condition
          </Button>
          <Menu
            anchorEl={button}
            open={button !== null}
            onClose={() => setButton(null)}
          >
            {Object.entries(items).map(([item, {name}]) => (
              <MenuItem key={item} onClick={() => add(item)}>
                {name}
              </MenuItem>
            ))}
          </Menu>
        </Box>
      </Stack>
    </Box>
  );
}

/** How long the operator must stop typing before the script requests a new sentence, in milliseconds. */
const describeDelay = 300;

/** Returns the sentence of audience, or the error of requesting it. Both are undefined until the first response. */
function useSentence(audience: Audience): {sentence?: string; error?: Error} {
  const [result, setResult] = useState({});
  useEffect(() => {
    let current = true;
    const timer = setTimeout(async () => {
      const next = await describeAudience(audience).then(
        sentence => ({sentence}),
        error => ({error}),
      );
      // A response can arrive after the one of a later request.
      if (current) {
        setResult(next);
      }
    }, describeDelay);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [audience]);
  return result;
}

interface AudienceInputsProps {
  audience: Audience;
  onChange: (audience: Audience) => void;
  /** Why the delivery server rejected the popup, or undefined if it did not. */
  invalid: InvalidValueError | undefined;
  propertyNames: string[];
  countriesUnavailable: boolean;
}

/** The inputs for the users to whom a popup is shown, with a sentence that describes them. */
export function AudienceInputs({
  audience,
  onChange,
  invalid,
  propertyNames,
  countriesUnavailable,
}: AudienceInputsProps) {
  const {shared, groups} = audience;
  const {sentence, error} = useSentence(audience);
  const incomplete = error instanceof InvalidValueError ? error : undefined;
  // Conditions are incomplete while the operator enters them, so only saving them shows the reason as an error.
  const reason = (field: string) => {
    const shown = [invalid, incomplete].find(error => error?.field === field);
    return (
      shown && (
        <FormHelperText error={shown === invalid}>
          {shown.message}
        </FormHelperText>
      )
    );
  };
  const context = {propertyNames, countriesUnavailable, reason};
  return (
    <>
      <Alert
        severity={error && !incomplete ? 'error' : 'info'}
        // The sentence changes while the operator types, so screen readers should not interrupt them.
        role="status"
      >
        {incomplete
          ? 'The sentence of the audience appears here when all the conditions are complete.'
          : (error?.message ?? sentence ?? '\u00a0')}
      </Alert>
      <Place
        {...context}
        field="shared"
        title="Shared conditions"
        description="Users must meet all of these conditions. Without conditions, the popup is shown to every user."
        conditions={shared}
        onChange={conditions => onChange({...audience, shared: conditions})}
      />
      {groups.length > 0 && (
        <Typography variant="body2" sx={{fontWeight: 600}}>
          and all the conditions of at least one of these groups
        </Typography>
      )}
      {groups.map((conditions, i) => (
        <Place
          {...context}
          key={i}
          field={`groups.${i}`}
          title={`“Or” group ${i + 1}`}
          conditions={conditions}
          onChange={changed =>
            onChange({...audience, groups: groups.with(i, changed)})
          }
        />
      ))}
      <Box>
        <Button
          variant="outlined"
          onClick={() => onChange({...audience, groups: [...groups, []]})}
        >
          Add an “or” group
        </Button>
      </Box>
    </>
  );
}
