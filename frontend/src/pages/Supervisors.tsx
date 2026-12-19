import { useState, type ReactNode } from 'react';
import { continueSupervisors, pauseSupervisors, terminateSupervisors, type Supervisor, type SupervisorsOverview } from '../api';
import { Badge, Button, cell, dash, Empty, ErrorNotice, Loading, Section, Table } from '../components';
import type { Polled } from '../usePolling';

function queueSummary(s: Supervisor): string {
	return s.queues.map((q) => (s.balance === 'off' ? `${q.name} ${q.running}` : `${q.name} ${q.running}/${q.slots}`)).join(' · ');
}

export function Supervisors({ data, error, refresh }: Polled<SupervisorsOverview>) {
	const [pending, setPending] = useState(false);
	const [actionError, setActionError] = useState<Error | null>(null);

	async function act(action: () => Promise<void>) {
		setPending(true);
		try {
			await action();
			setActionError(null);
		} catch (err) {
			setActionError(err instanceof Error ? err : new Error(String(err)));
		} finally {
			setPending(false);
			refresh();
		}
	}

	const terminate = () => {
		if (window.confirm('Stop every queue-go process? They only come back if a process manager restarts them.')) {
			void act(terminateSupervisors);
		}
	};

	const actions: ReactNode = data && (
		<div className="flex gap-2">
			{data.paused ? (
				<Button disabled={pending} onClick={() => act(() => continueSupervisors())}>
					Continue all
				</Button>
			) : (
				<Button disabled={pending} onClick={() => act(() => pauseSupervisors())}>
					Pause all
				</Button>
			)}
			<Button kind="danger" disabled={pending} onClick={terminate}>
				Terminate
			</Button>
		</div>
	);

	return (
		<Section title="Supervisors" actions={actions}>
			{error && <ErrorNotice error={error} />}
			{actionError && <ErrorNotice error={actionError} />}
			{!data && !error && <Loading />}
			{data && data.processes.length === 0 && (
				<Empty>
					queue-go is not running. Start it with the <span className="font-mono">queue-go</span> command if you use
					queue-go's workers.
				</Empty>
			)}
			{data?.processes.map((process) => (
				<div key={process.name} className="mb-4">
					<h3 className="mb-1 font-mono text-sm font-medium">{process.name}</h3>
					<Table head={['Supervisor', 'Connection', 'Balance', 'Queues', 'Max jobs', 'Action']}>
						{process.supervisors.map((s) => (
							<tr key={s.name}>
								<td className={`${cell} font-mono`}>{s.name}</td>
								<td className={`${cell} font-mono`}>{s.connection}</td>
								<td className={cell}>{s.balance}</td>
								<td className={`${cell} tabular-nums`}>{s.paused ? <Badge value="paused" /> : queueSummary(s) || dash}</td>
								<td className={`${cell} tabular-nums`}>{s.max_jobs}</td>
								<td className={cell}>
									<Button
										disabled={pending || data.paused}
										onClick={() => act(() => (s.paused ? continueSupervisors(s.name) : pauseSupervisors(s.name)))}
									>
										{s.paused ? 'Continue' : 'Pause'}
										<span className="sr-only"> {s.name}</span>
									</Button>
								</td>
							</tr>
						))}
					</Table>
				</div>
			))}
		</Section>
	);
}
