import { useCallback } from 'react';
import { getMetrics, type MetricKind } from '../api';
import { cell, duration, Empty, ErrorNotice, Loading, Section, shortName, Table, Time } from '../components';
import { usePolling } from '../usePolling';

const tabs: { kind: MetricKind; href: string; label: string }[] = [
	{ kind: 'jobs', href: '#/metrics', label: 'Jobs' },
	{ kind: 'queues', href: '#/metrics/queues', label: 'Queues' },
];

export function metricHref(kind: MetricKind, name: string): string {
	return `#/metrics/${kind}/${encodeURIComponent(name)}`;
}

export function Metrics({ kind }: { kind: MetricKind }) {
	const { data, error } = usePolling(
		useCallback(() => getMetrics(kind), [kind]),
		30_000,
	);

	return (
		<Section
			title="Metrics"
			actions={
				<nav aria-label="Metrics">
					<ul className="flex gap-1 text-sm">
						{tabs.map((tab) => (
							<li key={tab.kind}>
								<a
									href={tab.href}
									aria-current={tab.kind === kind ? 'page' : undefined}
									className={`block rounded border px-3 py-1 font-medium ${
										tab.kind === kind
											? 'border-slate-900 bg-slate-900 text-white dark:border-slate-100 dark:bg-slate-100 dark:text-slate-900'
											: 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:bg-slate-700'
									}`}
								>
									{tab.label}
								</a>
							</li>
						))}
					</ul>
				</nav>
			}
		>
			{error && <ErrorNotice error={error} />}
			{!data && !error && <Loading />}
			{data && !data.graphs_available && (
				<div className="mb-3">
					<Empty>Graphs need completed jobs to be kept for at least 10 minutes (QUEUE_GO_KEEP_COMPLETED).</Empty>
				</div>
			)}
			{data && data.snapshot_at === null && <Empty>No snapshots yet. Graphs need the scheduler running, or run queue-go:snapshot.</Empty>}
			{data && data.snapshot_at !== null && (
				<>
					<p className="mb-3 text-sm text-slate-600 dark:text-slate-400">
						Newest snapshot ended <Time value={data.snapshot_at} />
					</p>
					{data.entries.length === 0 ? (
						<Empty>No {kind} in the kept snapshots</Empty>
					) : (
						<Table head={[kind === 'jobs' ? 'Job' : 'Queue', 'Throughput', 'Runtime']}>
							{data.entries.map((entry) => (
								<tr key={entry.name} className="hover:bg-slate-50 dark:hover:bg-slate-800/50">
									<td className={cell}>
										<a href={metricHref(kind, entry.name)} title={entry.name} className="font-mono text-blue-700 hover:underline dark:text-blue-400">
											{kind === 'jobs' ? shortName(entry.name) : entry.name}
										</a>
									</td>
									<td className={`${cell} tabular-nums`}>{entry.throughput.toLocaleString()}</td>
									<td className={`${cell} whitespace-nowrap tabular-nums`}>
										{entry.runtime_ms === null ? <span className="text-slate-400 dark:text-slate-500">—</span> : duration(entry.runtime_ms)}
									</td>
								</tr>
							))}
						</Table>
					)}
				</>
			)}
		</Section>
	);
}
