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
		<section className="mb-8">
			<a href={kind === 'jobs' ? '#/metrics' : '#/metrics/queues'} className="text-sm text-blue-700 hover:underline dark:text-blue-400">
				← {kind === 'jobs' ? 'Jobs' : 'Queues'} metrics
			</a>
			<h2 className="mt-1 mb-3 font-mono text-lg font-semibold break-all">{name}</h2>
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
