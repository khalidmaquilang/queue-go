import { useCallback, type ReactNode } from 'react';
import { ApiError, getJob } from '../api';
import { Badge, duration, Empty, ErrorNotice, Loading, Section, shortName, Table, tagHref, Time } from '../components';
import { usePolling } from '../usePolling';

function Field({ label, children }: { label: string; children: ReactNode }) {
	return (
		<div className="grid grid-cols-[7rem_1fr] gap-3 border-t-2 border-(--qg-line-soft) px-[1.125rem] py-2.5 first:border-t-0 sm:grid-cols-[10rem_1fr]">
			<dt className="qg-muted font-semibold">{label}</dt>
			<dd className="min-w-0 break-words">{children}</dd>
		</div>
	);
}

export function JobDetail({ id }: { id: string }) {
	const { data: job, error } = usePolling(
		useCallback(() => getJob(id), [id]),
		3000,
	);

	if (error instanceof ApiError && error.status === 404) {
		return (
			<Section title="Job">
				<Empty>
					This job is not tracked: it may have been pruned, or it ran before queue-go was installed. <span className="qg-mono">{id}</span>
				</Empty>
			</Section>
		);
	}

	return (
		<>
			<section className="mb-8">
				{error && <ErrorNotice error={error} />}
				{!job && !error && <Loading />}
				{job && (
					<div className="flex flex-wrap items-center gap-x-3 gap-y-2">
						<h2 className="qg-h2 font-mono break-all" title={job.name}>
							{shortName(job.name)}
						</h2>
						<Badge value={job.status} />
						<span className="qg-muted qg-mono whitespace-nowrap">
							{job.connection}:{job.queue}
						</span>
					</div>
				)}
			</section>
			{job && job.error && (
				<Section title="Error">
					<pre className="qg-notice qg-pre block whitespace-pre-wrap break-words" data-tone="error">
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
									<td className="qg-num">{a.number}</td>
									<td>
										<Time value={a.started_at} />
									</td>
									<td className="qg-num whitespace-nowrap">{duration(a.duration_ms)}</td>
									<td>
										<Badge value={a.outcome} />
									</td>
									<td className="qg-error-text min-w-60 whitespace-pre-wrap break-words">{a.error}</td>
								</tr>
							))}
						</Table>
					)}
				</Section>
			)}
			{job && (
				<Section title="Job">
					<dl className="qg-panel overflow-x-auto">
						<Field label="ID">
							<span className="qg-mono">{job.id}</span>
						</Field>
						<Field label="Name">
							<span className="qg-mono">{job.name}</span>
						</Field>
						<Field label="Connection">
							<span className="qg-mono">{job.connection}</span>
						</Field>
						<Field label="Queue">
							<span className="qg-mono">{job.queue}</span>
						</Field>
						<Field label="Batch">
							{job.batch_id ? (
								<a href={`#/batches/${encodeURIComponent(job.batch_id)}`} className="qg-link qg-mono">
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
										<a key={tag} href={tagHref('/pending', tag)} className="qg-link qg-mono">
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
				</Section>
			)}
			{job && (
				<Section title="Data">
					<pre className="qg-panel qg-pre">{JSON.stringify(job.data, null, 2)}</pre>
				</Section>
			)}
		</>
	);
}
