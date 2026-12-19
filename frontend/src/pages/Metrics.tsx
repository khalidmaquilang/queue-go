import { useCallback } from 'react';
import { getMetrics, type MetricKind } from '../api';
import { dash, duration, Empty, ErrorNotice, Loading, Section, shortName, Table, Time } from '../components';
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
					<ul className="qg-seg">
						{tabs.map((tab) => (
							<li key={tab.kind}>
								<a
									href={tab.href}
									aria-current={tab.kind === kind ? 'page' : undefined}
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
			{data && data.graphs_available && data.snapshot_at === null && <Empty>No snapshots yet. Graphs need the scheduler running, or run queue-go:snapshot.</Empty>}
			{data && data.snapshot_at !== null && (
				<>
					<p className="qg-muted mb-3">
						Newest snapshot ended <Time value={data.snapshot_at} />
					</p>
					{data.entries.length === 0 ? (
						<Empty>No {kind} in the kept snapshots</Empty>
					) : (
						<Table head={[kind === 'jobs' ? 'Job' : 'Queue', 'Throughput (per 5 min)', 'Runtime']}>
							{data.entries.map((entry) => (
								<tr key={entry.name} className="qg-row-link">
									<td>
										<a href={metricHref(kind, entry.name)} title={entry.name} className="qg-link qg-mono">
											{kind === 'jobs' ? shortName(entry.name) : entry.name}
										</a>
									</td>
									<td className="qg-num">{entry.throughput.toLocaleString()}</td>
									<td className="qg-num whitespace-nowrap">
										{entry.runtime_ms === null ? dash : duration(entry.runtime_ms)}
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
