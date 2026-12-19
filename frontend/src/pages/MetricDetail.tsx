import { useCallback } from 'react';
import { ApiError, getMetricSeries, type MetricKind } from '../api';
import { Chart } from '../Chart';
import { duration, Empty, ErrorNotice, Loading } from '../components';
import { usePolling } from '../usePolling';

const count = (value: number) => value.toLocaleString();

export function MetricDetail({ kind, name }: { kind: MetricKind; name: string }) {
	const { data, error } = usePolling(
		useCallback(() => getMetricSeries(kind, name), [kind, name]),
		30_000,
	);
	const missing = error instanceof ApiError && error.status === 404;

	return (
		<section className="mb-10">
			<a href={kind === 'jobs' ? '#/metrics' : '#/metrics/queues'} className="qg-link inline-flex items-center gap-1.5">
				<svg aria-hidden="true" viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
					<path d="M9.5 3.5 5 8l4.5 4.5" />
				</svg>
				{kind === 'jobs' ? 'Jobs' : 'Queues'} metrics
			</a>
			<h2 className="qg-h2 mt-2 mb-4 font-mono break-all">{name}</h2>
			{missing && <Empty>No metrics for this entry.</Empty>}
			{error && !missing && <ErrorNotice error={error} />}
			{!data && !error && <Loading />}
			{data && !missing && (
				<div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
					<Chart
						title="Throughput (jobs per 5 min)"
						points={data.points.map((p) => ({ time: p.bucket, value: p.recorded ? p.throughput : null }))}
						format={count}
					/>
					<Chart
						title="Runtime (average)"
						points={data.points.map((p) => ({ time: p.bucket, value: p.recorded && p.runtime_ms !== null ? p.runtime_ms : null }))}
						format={duration}
					/>
				</div>
			)}
		</section>
	);
}
