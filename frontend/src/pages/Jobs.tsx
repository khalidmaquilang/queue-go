import { useCallback, useState } from 'react';
import { getJobs, type ListedJob } from '../api';
import { Badge, cell, duration, Empty, ErrorNotice, Loading, Pager, Section, shortName, Table, TagFilter, Time } from '../components';
import { usePolling } from '../usePolling';

function waitedOrRan(job: ListedJob, batch: boolean): string {
	if (job.status === 'completed' || (batch && job.status === 'failed')) {
		return job.duration_ms === null ? '—' : duration(job.duration_ms);
	}
	if (job.status === 'running' && job.reserved_at) {
		return duration(Date.now() - Date.parse(job.reserved_at));
	}

	return duration(Date.now() - Date.parse(job.dispatched_at));
}

export function JobsTable({ jobs, completed, batch = false }: { jobs: ListedJob[]; completed: boolean; batch?: boolean }) {
	return (
		<Table
			head={
				completed
					? ['Job', 'Queue', 'Status', 'Outcome', 'Dispatched', 'Runtime', 'Attempts']
					: ['Job', 'Queue', 'Status', 'Dispatched', batch ? 'Time' : 'Waited', 'Attempts']
			}
		>
			{jobs.map((job) => (
				<tr key={job.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/50">
					<td className={cell}>
						<a href={`#/jobs/${encodeURIComponent(job.id)}`} title={job.name} className="font-mono text-blue-700 hover:underline dark:text-blue-400">
							{shortName(job.name)}
						</a>
					</td>
					<td className={`${cell} font-mono whitespace-nowrap`}>
						{job.connection}:{job.queue}
					</td>
					<td className={cell}>
						<Badge value={job.status} />
					</td>
					{completed && <td className={cell}>{job.outcome ? <Badge value={job.outcome} /> : <Time value={null} />}</td>}
					<td className={cell}>
						<Time value={job.dispatched_at} />
					</td>
					<td className={`${cell} whitespace-nowrap tabular-nums`}>{waitedOrRan(job, batch)}</td>
					<td className={`${cell} tabular-nums`}>{job.attempts}</td>
				</tr>
			))}
		</Table>
	);
}

export function Jobs({ status, tag }: { status: 'pending' | 'completed'; tag: string }) {
	const [page, setPage] = useState(1);
	const { data, error } = usePolling(
		useCallback(() => getJobs(status, page, tag), [status, page, tag]),
		3000,
	);
	const title = status === 'pending' ? 'Pending jobs' : 'Completed jobs';
	const completed = status === 'completed';

	return (
		<Section title={title}>
			<TagFilter path={`/${status}`} tag={tag} />
			{error && <ErrorNotice error={error} />}
			{!data && !error && <Loading />}
			{data && data.data.length === 0 && page === 1 && <Empty>{tag ? 'No jobs with this tag.' : `No ${status} jobs`}</Empty>}
			{data && (data.data.length > 0 || page > 1) && (
				<>
					<JobsTable jobs={data.data} completed={completed} />
					<Pager page={data.page} perPage={data.per_page} shown={data.data.length} total={data.total} onPage={setPage} />
				</>
			)}
		</Section>
	);
}
