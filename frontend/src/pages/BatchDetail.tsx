import { useCallback, useState } from 'react';
import { ApiError, cancelBatch, getBatch, retryBatch } from '../api';
import { Badge, Button, Empty, ErrorNotice, Loading, Pager, ProgressBar, Section, Time } from '../components';
import { usePolling } from '../usePolling';
import { JobsTable } from './Jobs';

function Count({ label, value }: { label: string; value: number }) {
	return (
		<div className="rounded-lg border border-slate-200 bg-white px-4 py-3 dark:border-slate-800 dark:bg-slate-900">
			<dt className="text-xs text-slate-500 uppercase dark:text-slate-400">{label}</dt>
			<dd className="text-xl font-semibold tabular-nums">{value}</dd>
		</div>
	);
}

export function BatchDetail({ id }: { id: string }) {
	const [page, setPage] = useState(1);
	const { data, error, refresh } = usePolling(
		useCallback(() => getBatch(id, page), [id, page]),
		3000,
	);
	const [busy, setBusy] = useState<'retry' | 'cancel' | null>(null);
	const [confirmingCancel, setConfirmingCancel] = useState(false);
	const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

	async function act(kind: 'retry' | 'cancel', action: () => Promise<string>) {
		setBusy(kind);
		setConfirmingCancel(false);
		try {
			setNotice({ ok: true, text: await action() });
		} catch (err) {
			setNotice({ ok: false, text: err instanceof Error ? err.message : String(err) });
		} finally {
			setBusy(null);
			refresh();
		}
	}

	const retry = () =>
		act('retry', async () => {
			const { retried } = await retryBatch(id);
			return `Retried ${retried} ${retried === 1 ? 'job' : 'jobs'}.`;
		});
	const cancel = () =>
		act('cancel', async () => {
			await cancelBatch(id);
			return 'The batch was cancelled.';
		});

	if (error instanceof ApiError && error.status === 404) {
		return (
			<Section title="Batch">
				<Empty>
					This batch is not tracked: all of its jobs may have been pruned. <span className="font-mono">{id}</span>
				</Empty>
			</Section>
		);
	}

	const batch = data?.batch;
	const jobs = data?.jobs;
	const actions =
		batch && batch.status !== 'gone' ? (
			confirmingCancel ? (
				<div className="flex items-center gap-2 text-sm">
					<span>Cancel this batch?</span>
					<Button kind="danger" onClick={cancel}>
						Cancel batch
					</Button>
					<Button onClick={() => setConfirmingCancel(false)}>Keep running</Button>
				</div>
			) : (
				<div className="flex gap-2">
					<Button
						kind="primary"
						busy={busy === 'retry'}
						disabled={batch.failed_jobs === 0 || (batch.status !== 'running' && batch.status !== 'finished') || busy !== null}
						onClick={retry}
					>
						{busy === 'retry' ? 'Retrying…' : 'Retry failed'}
					</Button>
					<Button kind="danger" busy={busy === 'cancel'} disabled={batch.status !== 'running' || busy !== null} onClick={() => setConfirmingCancel(true)}>
						{busy === 'cancel' ? 'Cancelling…' : 'Cancel'}
					</Button>
				</div>
			)
		) : null;

	return (
		<>
			<Section title={batch ? batch.name || 'Batch' : 'Batch'} actions={actions}>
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
				{!batch && !error && <Loading />}
				{batch && (
					<div className="space-y-4 text-sm">
						<div className="flex flex-wrap items-center gap-3">
							<span className="font-mono">{batch.id}</span>
							<Badge value={batch.status} />
							{batch.created_at && (
								<span className="text-slate-500 dark:text-slate-400">
									Created <Time value={batch.created_at} />
								</span>
							)}
						</div>
						{batch.status === 'gone' ? (
							<Empty>This batch is no longer stored by the framework, so its figures are unavailable.</Empty>
						) : (
							<>
								<ProgressBar value={batch.progress} label="Batch progress" />
								<dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
									<Count label="Total" value={batch.total_jobs} />
									<Count label="Pending" value={batch.pending_jobs} />
									<Count label="Processed" value={batch.processed_jobs} />
									<Count label="Failed" value={batch.failed_jobs} />
								</dl>
							</>
						)}
					</div>
				)}
			</Section>
			{jobs && (
				<Section title="Jobs">
					{jobs.data.length === 0 && page === 1 ? (
						<Empty>No tracked jobs</Empty>
					) : (
						<>
							<JobsTable jobs={jobs.data} completed={false} batch />
							<Pager page={jobs.page} perPage={jobs.per_page} shown={jobs.data.length} total={jobs.total} onPage={setPage} />
						</>
					)}
				</Section>
			)}
		</>
	);
}
