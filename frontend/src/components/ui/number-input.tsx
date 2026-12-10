import * as React from "react";

import { Input } from "@/components/ui/input";

type NumberInputProps = Omit<React.ComponentProps<"input">, "type" | "value" | "onChange"> & {
  value: number;
  onValueChange: (value: number) => void;
};

// A number field you can clear and type into. A plain controlled
// <input type="number"> bound to a number turns "" back into 0 on every
// keystroke, so the 0 can never be deleted. This keeps what the person typed
// while they edit and only shows the stored number again when they leave.
// An empty field counts as 0.
const NumberInput = React.forwardRef<HTMLInputElement, NumberInputProps>(
  ({ value, onValueChange, onFocus, onBlur, ...props }, ref) => {
    const [draft, setDraft] = React.useState<string | null>(null);

    return (
      <Input
        ref={ref}
        type="number"
        inputMode="numeric"
        value={draft ?? String(value)}
        onFocus={(e) => {
          // Typing then replaces the current value instead of adding to it.
          e.currentTarget.select();
          onFocus?.(e);
        }}
        onChange={(e) => {
          setDraft(e.target.value);
          const next = e.target.valueAsNumber;
          onValueChange(Number.isNaN(next) ? 0 : next);
        }}
        onBlur={(e) => {
          setDraft(null);
          onBlur?.(e);
        }}
        {...props}
      />
    );
  },
);
NumberInput.displayName = "NumberInput";

export { NumberInput };
