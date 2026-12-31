import {Button} from '@mui/material';
import {type ChangeEvent, type ReactNode, useRef} from 'react';

interface FileButtonProps {
  id?: string;
  /** The types of files that the operator can choose, as in the attribute accept. */
  accept: string;
  disabled?: boolean;
  onChoose: (file: File) => void;
  children: ReactNode;
}

/** A button for choosing a file. */
export function FileButton({
  id,
  accept,
  disabled,
  onChoose,
  children,
}: FileButtonProps) {
  const input = useRef<HTMLInputElement>(null);
  const handleChange = (event: ChangeEvent<HTMLInputElement>) => {
    const [file] = event.target.files!;
    if (file) {
      onChoose(file);
    }
    // Browsers fire no event when the operator chooses the same file again.
    event.target.value = '';
  };
  return (
    <>
      <input
        ref={input}
        type="file"
        hidden
        accept={accept}
        onChange={handleChange}
      />
      <Button
        id={id}
        variant="outlined"
        disabled={disabled}
        onClick={() => input.current!.click()}
      >
        {children}
      </Button>
    </>
  );
}
