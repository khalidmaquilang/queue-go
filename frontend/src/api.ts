export type Status = 'pending' | 'delayed' | 'running' | 'completed' | 'failed';

export type Outcome = 'succeeded' | 'released' | 'deleted' | 'debounced' | 'missing models' | 'retrying' | 'failed';

export interface Queue {
	connection: string;
	queue: string;
	pending: number;
	delayed: number;
	running: number;
}

export interface Job {
	id: string;
	name: string;
	connection: string;
	queue: string;
	status: Status;
	batch_id: string;
	dispatched_at: string;
	available_at: string | null;
	reserved_at: string | null;
	finished_at: string | null;
	attempts: number;
	error: string;
}

export interface Attempt {
	number: number;
	started_at: string;
	duration_ms: number;
	outcome: Outcome;
	error: string;
}

export interface JobDetail extends Job {
	data: unknown;
	attempt_log: Attempt[];
}

export interface FailedJob {
	id: string;
	name: string;
	connection: string;
	queue: string;
	error: string;
	failed_at: string | null;
	attempts: number;
}

export interface Page<T> {
	data: T[];
	page: number;
	per_page: number;
	total: number;
}

export interface FailedPage extends Page<FailedJob> {
	retryable: boolean;
	reason: string;
}

export interface RetryAllResult {
	retried: number;
	failed: number;
}

export class ApiError extends Error {
	constructor(
		message: string,
		readonly status: number,
	) {
		super(message);
	}
}

const root = document.getElementById('queue-go')!;

export const base = root.dataset.base ?? '';

async function request<T>(method: string, path: string): Promise<T> {
	const headers: Record<string, string> = { Accept: 'application/json' };
	if (method !== 'GET') {
		// Read on every write: the session's token changes when the user signs in or out.
		headers['X-CSRF-TOKEN'] = root.dataset.csrf ?? '';
	}

	let response: Response;
	try {
		response = await fetch(base + '/api/' + path, { method, headers, credentials: 'same-origin' });
	} catch {
		throw new ApiError('The dashboard could not reach the server.', 0);
	}

	if (!response.ok) {
		if (response.status === 403) {
			throw new ApiError('You are not allowed to view this dashboard.', 403);
		}
		const body = await response.json().catch(() => null);
		const message = typeof body?.message === 'string' && body.message !== '' ? body.message : response.statusText;
		throw new ApiError(message || `The request failed with status ${response.status}.`, response.status);
	}

	if (response.status === 204) {
		return undefined as T;
	}

	return response.json() as Promise<T>;
}

export function getQueues(): Promise<{ queues: Queue[] }> {
	return request('GET', 'queues');
}

export function getJobs(status: 'pending' | 'completed', page: number): Promise<Page<Job>> {
	return request('GET', `jobs?status=${status}&page=${page}`);
}

export function getJob(id: string): Promise<JobDetail> {
	return request('GET', `jobs/${encodeURIComponent(id)}`);
}

export function getFailed(page: number): Promise<FailedPage> {
	return request('GET', `failed?page=${page}`);
}

export function retryFailed(id: string): Promise<void> {
	return request('POST', `failed/${encodeURIComponent(id)}/retry`);
}

export function retryAllFailed(): Promise<RetryAllResult> {
	return request('POST', 'failed/retry');
}

export function deleteFailed(id: string): Promise<void> {
	return request('DELETE', `failed/${encodeURIComponent(id)}`);
}
