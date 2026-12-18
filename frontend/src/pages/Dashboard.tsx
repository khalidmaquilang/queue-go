import { getQueues } from '../api';
import { cell, Empty, ErrorNotice, Loading, Section, Table } from '../components';
import { usePolling } from '../usePolling';
import { Failed } from './Failed';

export function Dashboard() {
	const { data, error } = usePolling(getQueues, 3000);

	return (
		<>
			<Section title="Queues">
				{error && <ErrorNotice error={error} />}
				{!data && !error && <Loading />}
				{data && data.queues.length === 0 && <Empty>No queues in use</Empty>}
				{data && data.queues.length > 0 && (
					<Table head={['Connection', 'Queue', 'Pending', 'Delayed', 'Running']}>
						{data.queues.map((q) => (
							<tr key={`${q.connection}:${q.queue}`}>
								<td className={`${cell} font-mono`}>{q.connection}</td>
								<td className={`${cell} font-mono`}>{q.queue}</td>
								<td className={`${cell} tabular-nums`}>{q.pending}</td>
								<td className={`${cell} tabular-nums`}>{q.delayed}</td>
								<td className={`${cell} tabular-nums`}>{q.running}</td>
							</tr>
						))}
					</Table>
				)}
			</Section>
			<Failed />
		</>
	);
}
