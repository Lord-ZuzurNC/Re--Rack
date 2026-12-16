type SignedInAccount = { display_name?: string; email: string };
type LinkPrompt = { step: 'checking-link' } | { step: 'switch'; signedInAs: string };

export function linkPrompt(account: SignedInAccount | null): LinkPrompt {
	if (!account) return { step: 'checking-link' };
	return { step: 'switch', signedInAs: account.display_name || account.email };
}

export type LoginStep = 'email' | 'token' | 'checking-link' | 'failed-link' | 'switch';

export function linkFailure(step: LoginStep, signedIn: boolean): 'stay' | 'continue' | 'retry' {
	if (step === 'switch') return 'stay';
	return signedIn ? 'continue' : 'retry';
}
