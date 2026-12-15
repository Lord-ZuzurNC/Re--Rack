export const firstInvalid = (dialog: HTMLDialogElement) => dialog.querySelector<HTMLElement>('select:invalid, input:invalid, textarea:invalid');
