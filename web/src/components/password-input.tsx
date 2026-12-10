import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group"
import { IconEye, IconEyeOff } from "@tabler/icons-react"
import { useState } from "react"

/** A password field with a show/hide button, and an optional leading icon. */
export function PasswordInput({
  icon,
  className,
  ...props
}: Omit<React.ComponentProps<"input">, "type"> & { icon?: React.ReactNode }) {
  const [shown, setShown] = useState(false)
  const what = props["aria-label"]?.toLowerCase() ?? "password"
  return (
    <InputGroup className={className}>
      {icon && <InputGroupAddon>{icon}</InputGroupAddon>}
      <InputGroupInput {...props} type={shown ? "text" : "password"} />
      <InputGroupAddon align="inline-end">
        <InputGroupButton
          size="icon-xs"
          aria-label={`${shown ? "Hide" : "Show"} ${what}`}
          aria-pressed={shown}
          onClick={() => setShown(!shown)}
        >
          {shown ? <IconEyeOff /> : <IconEye />}
        </InputGroupButton>
      </InputGroupAddon>
    </InputGroup>
  )
}
