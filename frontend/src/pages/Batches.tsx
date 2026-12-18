import { useCallback, useState } from 'react';
import { getBatches } from '../api';
import { Badge, cell, Empty, ErrorNotice, Loading, Pager, ProgressBar, Section, Table, Time } from '../components';
import { usePolling } from '../usePolling';

export function Batches() {
	const [page, setPage] = useState(1);
	const { data, error } = usePolling(
		useCallback(() => getBatches(page), [page]),
		3000,
	);

	return (
		<Section title="Batches">
			{error && <ErrorNotice error={error} />}
			{!data && !error && <Loading />}
			{data && data.data.length === 0 && page === 1 && <Empty>No batches</Empty>}
			{data && (data.data.length > 0 || page > 1) && (
				<>
					<Table head={['Name', 'Progress', 'Failed', 'Created', 'Status']}>
						{data.data.map((batch) => (
							<tr key={batch.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/50">
								<td className={cell}>
									<a href={`#/batches/${encodeURIComponent(batch.id)}`} className="font-mono text-blue-700 hover:underline dark:text-blue-400">
										{batch.name || batch.id}
									</a>
								</td>
								{batch.status === 'gone' ? (
									<td colSpan={2} className={`${cell} text-slate-500 dark:text-slate-400`}>
										No longer stored
									</td>
								) : (
									<>
										<td className={cell}>
											<ProgressBar value={batch.progress} label={`Progress of ${batch.name || batch.id}`} />
										</td>
										<td className={`${cell} tabular-nums`}>{batch.failed_jobs}</td>
									</>
								)}
								<td className={cell}>
									<Time value={batch.created_at} />
								</td>
								<td className={cell}>
									<Badge value={batch.status} />
								</td>
							</tr>
						))}
					</Table>
					<Pager page={data.page} perPage={data.per_page} shown={data.data.length} total={data.total} onPage={setPage} />
				</>
			)}
		</Section>
	);
}
