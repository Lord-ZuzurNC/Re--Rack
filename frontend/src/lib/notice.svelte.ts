import type { StakesData } from './move';

// The app's two shared voices, mounted once in +layout.svelte: `say` confirms that something
// was saved (a status line that clears itself), `ask` asks before something is destroyed (a
// modal naming what goes and what follows, answered true only by its own action button).

export const notice = $state({ text: '', n: 0, undo: undefined as (() => void) | undefined });

/** Shows `text` as the confirmation of what just happened; a repeat of the same text shows again. */
export function say(text: string, undo?: () => void): void {
	notice.text = text;
	notice.undo = undo;
	notice.n++;
}

export type Tone = 'danger' | 'default';

export type AskFields = { cancel?: string; stakes?: StakesData; blocked?: boolean; links?: { href: string; label: string }[]; reason?: boolean; choices?: { id: number; label: string }[]; choiceAction?: (ids: number[]) => string; reasonValue?: string; selected?: number[] };

export interface Question {
	title: string;
	body: string;
	action: string;
	tone: Tone;
	fields?: AskFields;
	answer: (yes: boolean, reason?: string, selected?: number[]) => void;
}

export const asking = $state<{ q: Question | null }>({ q: null });

/**
 * Asks before a destructive step: `title` names the item ("Delete project Orion?"), `body`
 * says what follows, `action` labels the danger button. Resolves true only if it is pressed.
 */
export const ask = (title: string, body = '', action = 'Delete', tone: Tone = 'danger', fields?: AskFields): Promise<boolean> =>
	new Promise((answer) => {
		asking.q?.answer(false);
		asking.q = {
			title, body, action, tone, fields,
			answer: (yes, reason, selected) => {
				if (yes && fields) {
					fields.reasonValue = reason;
					fields.selected = selected;
				}
				answer(yes);
			}
		};
	});

/** Cancel a form, confirming first if the current values differ from the opening values. */
export async function dismissForm(dialog: HTMLDialogElement, dirty: boolean, busy = false): Promise<void> {
	if (busy) return;
	if (!dirty || await ask('Discard changes?', 'What you entered in this form is not saved.', 'Discard', 'danger', { cancel: 'Keep editing' })) dialog.close();
}
