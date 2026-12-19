import { useCallback, useState } from 'react';
import { deleteFailed, getFailed, retryAllFailed, retryFailed } from '../api';
import { Button, Empty, ErrorNotice, Loading, Notice, Pager, Section, shortName, Table, TagFilter, Time } from '../components';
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
			<div className="flex flex-wrap items-center gap-2">
				<span className="font-semibold">{data.retryable_total === 1 ? 'Retry the 1 failed job?' : `Retry all ${data.retryable_total} failed jobs?`}</span>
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
				<Notice ok={notice.ok} onDismiss={() => setNotice(null)}>
					{notice.text}
				</Notice>
			)}
			{data && !data.retryable && data.reason && (
				<p className="qg-notice mb-3" data-tone="warn">
					{data.reason}
				</p>
			)}
			{!data && !error && <Loading />}
			{data && data.data.length === 0 && page === 1 && <Empty>{tag ? 'No jobs with this tag.' : 'No failed jobs'}</Empty>}
			{data && (data.data.length > 0 || page > 1) && (
				<>
					<Table stack head={data.retryable ? ['Job', 'Queue', 'Failed', 'Attempts', 'Error', 'Actions'] : ['Job', 'Queue', 'Failed', 'Attempts', 'Error']}>
						{data.data.map((job) => (
							<tr key={job.id} className="qg-row-link">
								<td data-wide>
									<a href={`#/jobs/${encodeURIComponent(job.id)}`} title={job.name} className="qg-link qg-mono">
										{shortName(job.name)}
									</a>
								</td>
								<td className="qg-mono whitespace-nowrap">
									{job.connection}:{job.queue}
								</td>
								<td data-label="Failed">
									<Time value={job.failed_at} />
								</td>
								<td className="qg-num" data-label="Attempts">
									{job.attempts}
								</td>
								<td className="qg-error-text max-w-xl sm:min-w-60" data-wide title={job.error}>
									<div className="line-clamp-2 break-words">{firstLine(job.error)}</div>
								</td>
								{data.retryable && (
									<td className="whitespace-nowrap" data-wide>
										{!job.retryable ? (
											<span className="qg-muted text-xs whitespace-normal">
												Not stored by the application, so it cannot be retried here.
											</span>
										) : confirming?.kind === 'delete' && confirming.id === job.id ? (
											<div className="flex items-center gap-2">
												<span className="font-semibold">Delete?</span>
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
