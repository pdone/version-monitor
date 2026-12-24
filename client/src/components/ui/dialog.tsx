import * as React from 'react';
import { X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { useI18nStore } from '@/i18n';

interface DialogContextValue {
  titleId: string;
  descriptionId: string;
  setHasDescription: (has: boolean) => void;
}

const DialogContext = React.createContext<DialogContextValue | null>(null);

export interface DialogProps {
  open: boolean;
  onOpenChange?: (open: boolean) => void;
  className?: string;
  children: React.ReactNode;
  showCloseButton?: boolean;
  closeOnEscape?: boolean;
  closeOnOutsideClick?: boolean;
  ariaLabel?: string;
}

const Dialog = ({
  open,
  onOpenChange,
  className,
  children,
  showCloseButton = true,
  closeOnEscape = true,
  closeOnOutsideClick = true,
  ariaLabel,
}: DialogProps) => {
  const { t } = useI18nStore();
  const dialogRef = React.useRef<HTMLDialogElement>(null);
  const pressedOutside = React.useRef(false);
  const titleId = React.useId();
  const descriptionId = React.useId();
  const [hasDescription, setHasDescription] = React.useState(false);

  React.useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      dialog.showModal();
    } else if (!open && dialog.open) {
      dialog.close();
    }
  }, [open]);

  const isOutside = (event: React.PointerEvent<HTMLDialogElement>) => {
    const dialog = dialogRef.current;
    if (!dialog) return false;
    const rect = dialog.getBoundingClientRect();
    return (
      event.clientX < rect.left ||
      event.clientX > rect.right ||
      event.clientY < rect.top ||
      event.clientY > rect.bottom
    );
  };

  return (
    <DialogContext.Provider value={{ titleId, descriptionId, setHasDescription }}>
      <dialog
        ref={dialogRef}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabel ? undefined : titleId}
        aria-describedby={hasDescription ? descriptionId : undefined}
        className={cn(
          'app-dialog fixed inset-0 z-50 m-auto max-h-[90dvh] w-full max-w-lg overflow-y-auto rounded-lg border bg-background p-6 text-foreground shadow-lg open:grid open:gap-4',
          className
        )}
        onCancel={(event) => {
          event.preventDefault();
          if (closeOnEscape) {
            onOpenChange?.(false);
          }
        }}
        onClose={() => {
          if (open) {
            onOpenChange?.(false);
          }
        }}
        onPointerDown={(event) => {
          pressedOutside.current = closeOnOutsideClick && isOutside(event);
        }}
        onPointerUp={(event) => {
          if (pressedOutside.current && isOutside(event)) {
            onOpenChange?.(false);
          }
          pressedOutside.current = false;
        }}
      >
        {children}
        {showCloseButton && (
          <button
            type="button"
            onClick={() => onOpenChange?.(false)}
            className="absolute right-4 top-4 rounded-sm opacity-70 ring-offset-background transition-opacity hover:opacity-100 focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2"
            aria-label={t('common.close')}
          >
            <X className="h-4 w-4" />
          </button>
        )}
      </dialog>
    </DialogContext.Provider>
  );
};

const DialogHeader = ({
  className,
  ...props
}: React.HTMLAttributes<HTMLDivElement>) => (
  <div
    className={cn(
      'flex flex-col space-y-1.5 text-center sm:text-left',
      className
    )}
    {...props}
  />
);
DialogHeader.displayName = 'DialogHeader';

const DialogFooter = ({
  className,
  ...props
}: React.HTMLAttributes<HTMLDivElement>) => (
  <div
    className={cn(
      'flex flex-col-reverse sm:flex-row sm:justify-end sm:space-x-2',
      className
    )}
    {...props}
  />
);
DialogFooter.displayName = 'DialogFooter';

const DialogTitle = React.forwardRef<
  HTMLHeadingElement,
  React.HTMLAttributes<HTMLHeadingElement>
>(({ className, id, ...props }, ref) => {
  const context = React.useContext(DialogContext);
  return (
    <h2
      ref={ref}
      id={id ?? context?.titleId}
      className={cn(
        'text-lg font-semibold leading-none tracking-tight',
        className
      )}
      {...props}
    />
  );
});
DialogTitle.displayName = 'DialogTitle';

const DialogDescription = ({
  className,
  id,
  ...props
}: React.HTMLAttributes<HTMLParagraphElement>) => {
  const context = React.useContext(DialogContext);
  const setHasDescription = context?.setHasDescription;

  React.useEffect(() => {
    if (!setHasDescription) return;
    setHasDescription(true);
    return () => setHasDescription(false);
  }, [setHasDescription]);

  return (
    <p
      id={id ?? context?.descriptionId}
      className={cn('text-sm text-muted-foreground', className)}
      {...props}
    />
  );
};
DialogDescription.displayName = 'DialogDescription';

export {
  Dialog,
  DialogHeader,
  DialogFooter,
  DialogTitle,
  DialogDescription,
};
