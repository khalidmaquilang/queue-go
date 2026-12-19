import type { ReactNode } from 'react';
import { getQueues, getStats, type Queue, type QueueLeader, type Stats, type SupervisorsOverview } from '../api';
import { dash, duration, Empty, ErrorNotice, Loading, Section, Table, Time } from '../components';
import { usePolling, type Polled } from '../usePolling';
import { Failed } from './Failed';
import { Supervisors } from './Supervisors';

// past reads a period in the largest unit that divides it exactly, so the
// label never rounds the window the count was taken over.
function past(minutes: number): string {
	const [n, unit] = minutes > 0 && minutes % 1440 === 0 ? [minutes / 1440, 'day'] : minutes > 0 && minutes % 60 === 0 ? [minutes / 60, 'hour'] : [minutes, 'minute'];

	return n === 1 ? `past ${unit}` : `past ${n} ${unit}s`;
}

function Tile({ label, note, hot = false, children }: { label: string; note?: ReactNode; hot?: boolean; children: ReactNode }) {
	return (
		<div className="qg-panel qg-tile" data-hot={hot}>
			<p className="qg-tile-label">{label}</p>
			<p className="qg-tile-value">{children}</p>
			<p className="qg-tile-note">{note}</p>
		</div>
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

function leaderName(leader: QueueLeader): string {
	return `${leader.connection}:${leader.queue}`;
}

function Tiles({ stats, queues }: { stats: Stats | null; queues: Queue[] | null }) {
	const wait = queues ? longestWait(queues) : null;
	const snapshotNote = (leader: QueueLeader | null) =>
		leader && (
			<span title={leaderName(leader)}>
				<span className="qg-mono text-xs">{leaderName(leader)}</span>
				{stats?.snapshot_is_old && (
					<span className="block">
						as of <Time value={stats.snapshot_at} />
					</span>
				)}
			</span>
		);

	return (
		<div className="mb-10 grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
			<Tile label="Jobs per minute">{stats ? stats.jobs_per_minute.toLocaleString() : dash}</Tile>
			<Tile label={stats ? `Jobs ${past(stats.recent_period_minutes)}` : 'Jobs past hour'}>{stats ? stats.recent_jobs.toLocaleString() : dash}</Tile>
			<Tile label={stats ? `Failed jobs ${past(stats.failed_period_minutes)}` : 'Failed jobs'}>{stats ? stats.failed_jobs.toLocaleString() : dash}</Tile>
			<Tile
				label="Longest wait"
				hot={wait !== null}
				note={
					wait && (
						<span className="qg-mono text-xs" title={leaderName(wait)}>
							{leaderName(wait)}
						</span>
					)
				}
			>
				{wait ? duration(wait.wait_seconds * 1000) : dash}
			</Tile>
			<Tile label="Max runtime" note={snapshotNote(stats?.max_runtime ?? null)}>
				{stats?.max_runtime ? duration(stats.max_runtime.runtime_ms) : dash}
			</Tile>
			<Tile label="Max throughput" note={snapshotNote(stats?.max_throughput ?? null)}>
				{stats?.max_throughput ? (
					<>
						{stats.max_throughput.throughput.toLocaleString()} <span className="qg-tile-unit">per 5 min</span>
					</>
				) : (
					dash
				)}
			</Tile>
		</div>
	);
}

export function Dashboard({ supervisors }: { supervisors: Polled<SupervisorsOverview> }) {
	const { data, error } = usePolling(getQueues, 3000);
	const { data: stats, error: statsError } = usePolling(getStats, 10_000);
	const longest = data ? longestWait(data.queues) : null;

	return (
		<>
			<section aria-label="Statistics">
				{statsError && <ErrorNotice error={statsError} />}
				<Tiles stats={stats} queues={data?.queues ?? null} />
			</section>
			<div className="grid grid-cols-1 gap-x-8 xl:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
				<Supervisors {...supervisors} />
				<Section title="Queues">
					{error && <ErrorNotice error={error} />}
					{!data && !error && <Loading />}
					{data && data.queues.length === 0 && <Empty>No queues in use</Empty>}
					{data && data.queues.length > 0 && (
						<Table stack head={['Connection', 'Queue', 'Pending', 'Delayed', 'Running', 'Wait']}>
							{data.queues.map((q) => (
								<tr key={`${q.connection}:${q.queue}`}>
									<td className="qg-mono">{q.connection}</td>
									<td className="qg-mono">{q.queue}</td>
									<td className="qg-num" data-label="Pending">
										{q.pending}
									</td>
									<td className="qg-num" data-label="Delayed">
										{q.delayed}
									</td>
									<td className="qg-num" data-label="Running">
										{q.running}
									</td>
									<td className="qg-num font-semibold whitespace-nowrap" data-label="Wait">
										{q.wait_seconds === null ? dash : <span className={q.connection === longest?.connection && q.queue === longest.queue ? 'qg-hot' : undefined}>{duration(q.wait_seconds * 1000)}</span>}
									</td>
								</tr>
							))}
						</Table>
					)}
				</Section>
			</div>
			<Failed tag="" />
		</>
	);
}
