import { errorText } from './text';
import { ApiError } from './api';

export function loadTask<T>(request: () => Promise<T>, apply: (data: T) => void, unauthorized: () => void) {
	let loading = $state(true);
	let error = $state('');
	let sequence = 0;
	async function run() {
		// Stryker disable next-line UpdateOperator: equivalent, any fresh value marks the newest attempt
		const attempt = ++sequence;
		loading = true;
		error = '';
		try {
			const data = await request();
			if (attempt === sequence) await apply(data);
		} catch (err) {
			if (attempt !== sequence) return;
			if (err instanceof ApiError && err.status === 401) unauthorized();
			else error = errorText(err);
		} finally {
			if (attempt === sequence) loading = false;
		}
	}
	return { get loading() { return loading; }, get error() { return error; }, run };
}
