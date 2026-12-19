import { useCallback, useState } from 'react';
import { deleteFailed, getFailed, retryAllFailed, retryFailed } from '../api';
import { Button, cell, Empty, ErrorNotice, Loading, Pager, Section, shortName, Table, TagFilter, Time } from '../components';
import { usePolling } from '../usePolling';

type Confirming = { kind: 'delete'; id: string } | { kind: 'retry-all' } | null;

function firstLine(text: string): string {
	return text.split('\n', 1)[0];
}

export function Failed({ tag }: { tag: string }) {
	const [page, setPage] = useState(1);
	const { data, error, refresh } = usePolling(
		useCallback(() => getFailed(page, tag), [page, tag]),
		3000,
	);
	const [busy, setBusy] = useState<Set<string>>(new Set());
	const [confirming, setConfirming] = useState<Confirming>(null);
	const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

	async function act(key: string, action: () => Promise<string>) {
		setBusy((b) => new Set(b).add(key));
		setConfirming(null);
		try {
			setNotice({ ok: true, text: await action() });
		} catch (err) {
			setNotice({ ok: false, text: err instanceof Error ? err.message : String(err) });
		} finally {
			setBusy((b) => {
				const next = new Set(b);
				next.delete(key);
				return next;
			});
			refresh();
		}
	}

	const retry = (id: string) =>
		act(id, async () => {
			await retryFailed(id);
			return 'The job was pushed back onto its queue.';
		});
	const remove = (id: string) =>
		act(id, async () => {
			await deleteFailed(id);
			return 'The failed job was deleted.';
		});
	const retryAll = () =>
		act('all', async () => {
			const { retried, failed } = await retryAllFailed();
			return `Retried ${retried} ${retried === 1 ? 'job' : 'jobs'}.` + (failed > 0 ? ` ${failed} could not be retried.` : '');
		});

	// retryable_total counts every failed job, not the filtered ones.
	const canRetryAll = !tag && data?.retryable && data.retryable_total > 0;
	const actions = canRetryAll ? (
		confirming?.kind === 'retry-all' ? (
			<div className="flex items-center gap-2 text-sm">
				<span>{data.retryable_total === 1 ? 'Retry the 1 failed job?' : `Retry all ${data.retryable_total} failed jobs?`}</span>
				<Button kind="primary" onClick={retryAll}>
					Retry all
				</Button>
				<Button onClick={() => setConfirming(null)}>Cancel</Button>
			</div>
		) : (
			<Button kind="primary" busy={busy.has('all')} onClick={() => setConfirming({ kind: 'retry-all' })}>
				{busy.has('all') ? 'Retrying…' : 'Retry all'}
			</Button>
		)
	) : null;

	return (
		<Section title="Failed jobs" actions={actions}>
			<TagFilter path="/failed" tag={tag} />
			{error && <ErrorNotice error={error} />}
			{notice && (
				<div
					role="status"
					className={`mb-3 flex items-start justify-between gap-4 rounded-lg border px-4 py-2 text-sm ${
						notice.ok
							? 'border-emerald-300 bg-emerald-50 text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-200'
							: 'border-red-300 bg-red-50 text-red-800 dark:border-red-800 dark:bg-red-950 dark:text-red-200'
					}`}
				>
					<span>{notice.text}</span>
					<button type="button" onClick={() => setNotice(null)} className="underline">
						Dismiss
					</button>
				</div>
			)}
			{data && !data.retryable && data.reason && (
				<p className="mb-3 rounded-lg border border-amber-300 bg-amber-50 px-4 py-2 text-sm text-amber-900 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-200">
					{data.reason}
				</p>
			)}
			{!data && !error && <Loading />}
			{data && data.data.length === 0 && page === 1 && <Empty>{tag ? 'No jobs with this tag.' : 'No failed jobs'}</Empty>}
			{data && (data.data.length > 0 || page > 1) && (
				<>
					<Table head={data.retryable ? ['Job', 'Queue', 'Failed', 'Attempts', 'Error', 'Actions'] : ['Job', 'Queue', 'Failed', 'Attempts', 'Error']}>
						{data.data.map((job) => (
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
									<Time value={job.failed_at} />
								</td>
								<td className={`${cell} tabular-nums`}>{job.attempts}</td>
								<td className={`${cell} max-w-xl min-w-60 font-mono text-xs text-red-700 dark:text-red-300`} title={job.error}>
									<div className="line-clamp-2 break-words">{firstLine(job.error)}</div>
								</td>
								{data.retryable && (
									<td className={`${cell} whitespace-nowrap`}>
										{!job.retryable ? (
											<span className="text-xs whitespace-normal text-slate-500 dark:text-slate-400">
												Not stored by the application, so it cannot be retried here.
											</span>
										) : confirming?.kind === 'delete' && confirming.id === job.id ? (
											<div className="flex items-center gap-2">
												<span className="text-xs">Delete?</span>
												<Button kind="danger" onClick={() => remove(job.id)}>
													Delete
												</Button>
												<Button onClick={() => setConfirming(null)}>Cancel</Button>
											</div>
										) : (
											<div className="flex gap-2">
												<Button busy={busy.has(job.id)} onClick={() => retry(job.id)}>
													Retry
												</Button>
												<Button kind="danger" busy={busy.has(job.id)} onClick={() => setConfirming({ kind: 'delete', id: job.id })}>
													Delete
												</Button>
											</div>
										)}
									</td>
								)}
							</tr>
						))}
					</Table>
					<Pager page={data.page} perPage={data.per_page} shown={data.data.length} total={data.total} onPage={setPage} />
				</>
			)}
		</Section>
	);
}
