import type { ReactNode } from 'react';
import { getQueues, getStats, getSupervisors, type Queue, type QueueLeader, type Stats, type SupervisorsState } from '../api';
import { cell, dash, duration, Empty, ErrorNotice, Loading, Section, Table, Time } from '../components';
import { usePolling } from '../usePolling';
import { Failed } from './Failed';
import { Supervisors } from './Supervisors';

// past reads a period in the largest unit that divides it exactly, so the
// label never rounds the window the count was taken over.
function past(minutes: number): string {
	const [n, unit] = minutes > 0 && minutes % 1440 === 0 ? [minutes / 1440, 'day'] : minutes > 0 && minutes % 60 === 0 ? [minutes / 60, 'hour'] : [minutes, 'minute'];

	return n === 1 ? `past ${unit}` : `past ${n} ${unit}s`;
}

function Tile({ label, note, children }: { label: string; note?: ReactNode; children: ReactNode }) {
	return (
		<div className="min-w-0 rounded-lg border border-slate-200 bg-white px-4 py-3 dark:border-slate-800 dark:bg-slate-900">
			<p className="text-xs font-medium text-slate-500 dark:text-slate-400">{label}</p>
			<p className="mt-1 truncate text-2xl font-semibold tabular-nums">{children}</p>
			{note && <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">{note}</p>}
		</div>
	);
}

function Leader({ leader, children }: { leader: QueueLeader; children: ReactNode }) {
	return (
		<span title={`${leader.connection}:${leader.queue}`}>
			<span className="font-mono text-base font-medium text-slate-600 dark:text-slate-300">
				{leader.connection}:{leader.queue}
			</span>{' '}
			{children}
		</span>
	);
}

function longestWait(queues: Queue[]): (Queue & { wait_seconds: number }) | null {
	let longest: (Queue & { wait_seconds: number }) | null = null;
	for (const q of queues) {
		if (q.wait_seconds !== null && (longest === null || q.wait_seconds > longest.wait_seconds)) {
			longest = { ...q, wait_seconds: q.wait_seconds };
		}
	}

	return longest;
}

const stateLabels: Record<SupervisorsState, string> = { running: 'Running', paused: 'Paused', inactive: 'Inactive' };

function Tiles({ stats, queues, state }: { stats: Stats | null; queues: Queue[] | null; state: SupervisorsState | null }) {
	const wait = queues ? longestWait(queues) : null;
	const asOf = stats?.snapshot_is_old ? (
		<>
			as of <Time value={stats.snapshot_at} />
		</>
	) : undefined;

	return (
		<div className="mb-8 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
			<Tile label="Status">{state ? stateLabels[state] : dash}</Tile>
			<Tile label="Jobs per minute">{stats ? stats.jobs_per_minute.toLocaleString() : dash}</Tile>
			<Tile label={stats ? `Jobs ${past(stats.recent_period_minutes)}` : 'Jobs past hour'}>{stats ? stats.recent_jobs.toLocaleString() : dash}</Tile>
			<Tile label={stats ? `Failed jobs ${past(stats.failed_period_minutes)}` : 'Failed jobs'}>{stats ? stats.failed_jobs.toLocaleString() : dash}</Tile>
			<Tile label="Longest wait">{wait ? <Leader leader={wait}>{duration(wait.wait_seconds * 1000)}</Leader> : dash}</Tile>
			<Tile label="Max runtime" note={asOf}>
				{stats?.max_runtime ? <Leader leader={stats.max_runtime}>{duration(stats.max_runtime.runtime_ms)}</Leader> : dash}
			</Tile>
			<Tile label="Max throughput" note={asOf}>
				{stats?.max_throughput ? <Leader leader={stats.max_throughput}>
						{stats.max_throughput.throughput.toLocaleString()} <span className="text-sm font-normal text-slate-500 dark:text-slate-400">per 5 min</span>
					</Leader> : dash}
			</Tile>
		</div>
	);
}

export function Dashboard() {
	const { data, error } = usePolling(getQueues, 3000);
	const { data: stats, error: statsError } = usePolling(getStats, 10_000);
	const supervisors = usePolling(getSupervisors, 3000);

	return (
		<>
			<section aria-label="Statistics">
				{statsError && <ErrorNotice error={statsError} />}
				<Tiles stats={stats} queues={data?.queues ?? null} state={supervisors.data?.state ?? null} />
			</section>
			<Section title="Queues">
				{error && <ErrorNotice error={error} />}
				{!data && !error && <Loading />}
				{data && data.queues.length === 0 && <Empty>No queues in use</Empty>}
				{data && data.queues.length > 0 && (
					<Table head={['Connection', 'Queue', 'Pending', 'Delayed', 'Running', 'Wait']}>
						{data.queues.map((q) => (
							<tr key={`${q.connection}:${q.queue}`}>
								<td className={`${cell} font-mono`}>{q.connection}</td>
								<td className={`${cell} font-mono`}>{q.queue}</td>
								<td className={`${cell} tabular-nums`}>{q.pending}</td>
								<td className={`${cell} tabular-nums`}>{q.delayed}</td>
								<td className={`${cell} tabular-nums`}>{q.running}</td>
								<td className={`${cell} whitespace-nowrap tabular-nums`}>{q.wait_seconds === null ? dash : duration(q.wait_seconds * 1000)}</td>
							</tr>
						))}
					</Table>
				)}
			</Section>
			<Supervisors {...supervisors} />
			<Failed tag="" />
		</>
	);
}
