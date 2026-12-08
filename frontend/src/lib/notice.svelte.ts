// The app's two shared voices, mounted once in +layout.svelte: `say` confirms that something
// was saved (a status line that clears itself), `ask` asks before something is destroyed (a
// modal naming what goes and what follows, answered true only by its own action button).

export const notice = $state({ text: '', n: 0 });

/** Shows `text` as the confirmation of what just happened; a repeat of the same text shows again. */
export function say(text: string): void {
	notice.text = text;
	notice.n++;
}

export interface Question {
	title: string;
	body: string;
	action: string;
	answer: (yes: boolean) => void;
}

export const asking = $state<{ q: Question | null }>({ q: null });

/**
 * Asks before a destructive step: `title` names the item ("Delete project Orion?"), `body`
 * says what follows, `action` labels the danger button. Resolves true only if it is pressed.
 */
export const ask = (title: string, body = '', action = 'Delete'): Promise<boolean> =>
	new Promise((answer) => {
		asking.q?.answer(false);
		asking.q = { title, body, action, answer };
	});
