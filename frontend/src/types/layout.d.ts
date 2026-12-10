interface PopupProps {
  prompt: string;
  // Confirm callbacks are prompt-specific (event, selected resources, ...);
  // each prompt supplies its own signature at the showHover call site.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  confirm?: ((...args: any[]) => void) | null;
  action?: PopupAction;
  saveAction?: () => void;
  props?: Record<string, unknown> | null;
  close?: (() => Promise<string>) | null;
}

type PopupAction = (e: Event) => void;
