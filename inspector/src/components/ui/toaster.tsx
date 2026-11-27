import { Toast, ToastAction, ToastDescription, ToastRegion, ToastTitle } from '@ui-sdk/react/toast'
import { CircleCheckIcon, InfoIcon, Loader2Icon, OctagonXIcon, TriangleAlertIcon } from 'lucide-react'

export { toast } from '@ui-sdk/react/toast'

const icons = {
  success: <CircleCheckIcon className="size-4" />,
  info: <InfoIcon className="size-4" />,
  warning: <TriangleAlertIcon className="size-4" />,
  error: <OctagonXIcon className="size-4" />,
  loading: <Loader2Icon className="size-4 animate-spin" />,
}

// A stack of toasts in the bottom right corner, drawn as sonner draws them;
// styles.css lays out the stack.
export function Toaster() {
  return (
    <ToastRegion side="bottom" align="end" maxVisible={3} className="toaster" aria-label="Notifications">
      {t => (
        <Toast className="toast">
          {t.type && t.type !== 'default' && <span className="-ml-[3px] mr-1 flex size-4 shrink-0 items-center">{icons[t.type]}</span>}
          <div className="flex min-w-0 flex-col gap-0.5">
            <ToastTitle className="leading-normal font-medium" />
            <ToastDescription className="leading-[1.4] text-[hsl(0_0%_91%)]" />
          </div>
          {t.action && <ToastAction className="ml-auto h-6 shrink-0 rounded-sm bg-popover-foreground px-2 text-xs font-medium text-popover" />}
        </Toast>
      )}
    </ToastRegion>
  )
}
