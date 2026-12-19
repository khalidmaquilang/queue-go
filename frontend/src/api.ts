export type Status = 'pending' | 'delayed' | 'running' | 'completed' | 'failed';

export type Outcome = 'succeeded' | 'released' | 'deleted' | 'debounced' | 'missing models' | 'retrying' | 'failed';

export interface Queue {
	connection: string;
	queue: string;
	pending: number;
	delayed: number;
	running: number;
	wait_seconds: number | null;
}

export interface QueueLeader {
	connection: string;
	queue: string;
}

export interface Stats {
	jobs_per_minute: number;
	recent_jobs: number;
	recent_period_minutes: number;
	failed_jobs: number;
	failed_period_minutes: number;
	snapshot_at: string | null;
	snapshot_is_old: boolean;
	max_runtime: (QueueLeader & { runtime_ms: number }) | null;
	max_throughput: (QueueLeader & { throughput: number }) | null;
}

export type MetricKind = 'jobs' | 'queues';

export interface MetricEntry {
	name: string;
	throughput: number;
	runtime_ms: number | null;
}

export interface MetricsList {
	kind: MetricKind;
	snapshot_at: string | null;
	graphs_available: boolean;
	entries: MetricEntry[];
}

export interface MetricPoint {
	bucket: string;
	recorded: boolean;
	throughput: number;
	runtime_ms: number | null;
}

export interface MetricSeries {
	kind: MetricKind;
	name: string;
	bucket_minutes: number;
	points: MetricPoint[];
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
	tags: string[];
}

export interface ListedJob extends Job {
	outcome: Outcome | '';
	duration_ms: number | null;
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
	retryable: boolean;
	tags: string[];
}

export type BatchStatus = 'running' | 'finished' | 'cancelled' | 'gone';

export interface Batch {
	id: string;
	name: string;
	status: BatchStatus;
	total_jobs: number;
	pending_jobs: number;
	processed_jobs: number;
	failed_jobs: number;
	progress: number;
	created_at: string | null;
	cancelled_at: string | null;
	finished_at: string | null;
}

export interface BatchDetail {
	batch: Batch;
	jobs: Page<ListedJob>;
}

export interface Page<T> {
	data: T[];
	page: number;
	per_page: number;
	total: number;
}

export interface FailedPage extends Page<FailedJob> {
	retryable: boolean;
	retryable_total: number;
	reason: string;
}

export interface RetryAllResult {
	retried: number;
	failed: number;
}

export type SupervisorsState = 'running' | 'paused' | 'inactive';

export interface SupervisorQueue {
	name: string;
	slots: number;
	running: number;
}

export interface Supervisor {
	name: string;
	connection: string;
	balance: 'off' | 'simple' | 'auto';
	max_jobs: number;
	paused: boolean;
	pause_requested: boolean;
	queues: SupervisorQueue[];
}

export interface SupervisorsOverview {
	state: SupervisorsState;
	paused: boolean;
	processes: { name: string; supervisors: Supervisor[] }[];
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

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
	const headers: Record<string, string> = { Accept: 'application/json' };
	if (method !== 'GET') {
		headers['X-CSRF-TOKEN'] = root.dataset.csrf ?? '';
	}
	if (body !== undefined) {
		headers['Content-Type'] = 'application/json';
	}

	let response: Response;
	try {
		response = await fetch(base + '/api/' + path, { method, headers, credentials: 'same-origin', body: body === undefined ? undefined : JSON.stringify(body) });
	} catch {
		throw new ApiError('The dashboard could not reach the server.', 0);
	}

	if (!response.ok) {
		if (response.status === 403) {
			// The page's token is the one it was served with, so a session
			// that changed since then fails every write until a reload.
			if (response.headers.get('X-CSRF-Error') === 'token-mismatch') {
				throw new ApiError('Your session changed. Reload the page and try again.', 403);
			}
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

export function getStats(): Promise<Stats> {
	return request('GET', 'stats');
}

export function getMetrics(kind: MetricKind): Promise<MetricsList> {
	return request('GET', `metrics?kind=${kind}`);
}

export function getMetricSeries(kind: MetricKind, name: string): Promise<MetricSeries> {
	return request('GET', `metrics/series?kind=${kind}&name=${encodeURIComponent(name)}`);
}

export function getJobs(status: 'pending' | 'completed', page: number, tag: string): Promise<Page<ListedJob>> {
	return request('GET', `jobs?status=${status}&page=${page}${tag ? `&tag=${encodeURIComponent(tag)}` : ''}`);
}

export function getJob(id: string): Promise<JobDetail> {
	return request('GET', `jobs/${encodeURIComponent(id)}`);
}

export function getFailed(page: number, tag: string): Promise<FailedPage> {
	return request('GET', `failed?page=${page}${tag ? `&tag=${encodeURIComponent(tag)}` : ''}`);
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

export function getBatches(page: number): Promise<Page<Batch>> {
	return request('GET', `batches?page=${page}`);
}

export function getBatch(id: string, page: number): Promise<BatchDetail> {
	return request('GET', `batches/${encodeURIComponent(id)}?page=${page}`);
}

export function retryBatch(id: string): Promise<{ retried: number }> {
	return request('POST', `batches/${encodeURIComponent(id)}/retry`);
}

export function cancelBatch(id: string): Promise<void> {
	return request('POST', `batches/${encodeURIComponent(id)}/cancel`);
}

export function getSupervisors(): Promise<SupervisorsOverview> {
	return request('GET', 'supervisors');
}

export function pauseSupervisors(supervisor?: string): Promise<void> {
	return request('POST', 'supervisors/pause', supervisor ? { supervisor } : undefined);
}

export function continueSupervisors(supervisor?: string): Promise<void> {
	return request('POST', 'supervisors/continue', supervisor ? { supervisor } : undefined);
}

export function terminateSupervisors(): Promise<void> {
	return request('POST', 'supervisors/terminate');
}
