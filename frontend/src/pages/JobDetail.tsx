import { useCallback, type ReactNode } from 'react';
import { ApiError, getJob } from '../api';
import { Badge, cell, duration, Empty, ErrorNotice, Loading, Section, Table, tagHref, Time } from '../components';
import { usePolling } from '../usePolling';

function Field({ label, children }: { label: string; children: ReactNode }) {
	return (
		<div className="grid grid-cols-[8rem_1fr] gap-2 px-4 py-2 sm:grid-cols-[10rem_1fr]">
			<dt className="text-slate-500 dark:text-slate-400">{label}</dt>
			<dd className="min-w-0 break-words">{children}</dd>
		</div>
	);
}

const panel = 'overflow-x-auto rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900';

export function JobDetail({ id }: { id: string }) {
	const { data: job, error } = usePolling(
		useCallback(() => getJob(id), [id]),
		3000,
	);

	if (error instanceof ApiError && error.status === 404) {
		return (
			<Section title="Job">
				<Empty>
					This job is not tracked: it may have been pruned, or it ran before queue-go was installed. <span className="font-mono">{id}</span>
				</Empty>
			</Section>
		);
	}

	return (
		<>
			<Section title="Job">
				{error && <ErrorNotice error={error} />}
				{!job && !error && <Loading />}
				{job && (
					<dl className={`${panel} divide-y divide-slate-100 text-sm dark:divide-slate-800`}>
						<Field label="ID">
							<span className="font-mono">{job.id}</span>
						</Field>
						<Field label="Name">
							<span className="font-mono">{job.name}</span>
						</Field>
						<Field label="Status">
							<Badge value={job.status} />
						</Field>
						<Field label="Connection">
							<span className="font-mono">{job.connection}</span>
						</Field>
						<Field label="Queue">
							<span className="font-mono">{job.queue}</span>
						</Field>
						<Field label="Batch">
							{job.batch_id ? (
								<a href={`#/batches/${encodeURIComponent(job.batch_id)}`} className="font-mono text-blue-700 hover:underline dark:text-blue-400">
									{job.batch_id}
								</a>
							) : (
								<Time value={null} />
							)}
						</Field>
						{job.tags.length > 0 && (
							<Field label="Tags">
								<div className="flex flex-wrap gap-x-3 gap-y-1">
									{job.tags.map((tag) => (
										<a key={tag} href={tagHref('/pending', tag)} className="font-mono text-blue-700 hover:underline dark:text-blue-400">
											{tag}
										</a>
									))}
								</div>
							</Field>
						)}
						<Field label="Dispatched">
							<Time value={job.dispatched_at} />
						</Field>
						<Field label="Available">
							<Time value={job.available_at} />
						</Field>
						<Field label="Reserved">
							<Time value={job.reserved_at} />
						</Field>
						<Field label="Finished">
							<Time value={job.finished_at} />
						</Field>
						<Field label="Attempts">{job.attempts}</Field>
					</dl>
				)}
			</Section>
			{job && job.error && (
				<Section title="Error">
					<pre className="overflow-x-auto rounded-lg border border-red-300 bg-red-50 p-4 font-mono text-xs whitespace-pre-wrap break-words text-red-800 dark:border-red-800 dark:bg-red-950 dark:text-red-200">
						{job.error}
					</pre>
				</Section>
			)}
			{job && (
				<Section title="Attempts">
					{job.attempt_log.length === 0 ? (
						<Empty>No attempts yet</Empty>
					) : (
						<Table head={['#', 'Started', 'Duration', 'Outcome', 'Error']}>
							{job.attempt_log.map((a, i) => (
								<tr key={i}>
									<td className={`${cell} tabular-nums`}>{a.number}</td>
									<td className={cell}>
										<Time value={a.started_at} />
									</td>
									<td className={`${cell} whitespace-nowrap tabular-nums`}>{duration(a.duration_ms)}</td>
									<td className={cell}>
										<Badge value={a.outcome} />
									</td>
									<td className={`${cell} min-w-60 font-mono text-xs whitespace-pre-wrap break-words text-red-700 dark:text-red-300`}>{a.error}</td>
								</tr>
							))}
						</Table>
					)}
				</Section>
			)}
			{job && (
				<Section title="Data">
					<pre className={`${panel} p-4 font-mono text-xs`}>{JSON.stringify(job.data, null, 2)}</pre>
				</Section>
			)}
		</>
	);
}
