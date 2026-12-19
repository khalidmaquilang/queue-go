import { useState, type ReactNode } from 'react';
import { continueSupervisors, pauseSupervisors, terminateSupervisors, type Supervisor, type SupervisorsOverview } from '../api';
import { Badge, Button, dash, Empty, ErrorNotice, Loading, Section } from '../components';
import type { Polled } from '../usePolling';

function queueSummary(s: Supervisor): string {
	return s.queues.map((q) => (s.balance === 'off' ? `${q.name} ${q.running}` : `${q.name} ${q.running}/${q.slots}`)).join(' · ');
}

const mostSquares = 40;

// A supervisor that splits its slots draws one group per queue. BalanceOff
// shares one pool, and a paused supervisor has no slots, so both draw MaxJobs.
function slotGroups(s: Supervisor): { key: string; slots: number; running: number }[] {
	const running = s.queues.reduce((n, q) => n + q.running, 0);
	if (s.paused || s.balance === 'off') {
		return [{ key: s.name, slots: Math.max(s.max_jobs, running), running }];
	}

	return s.queues.map((q) => ({ key: q.name, slots: Math.max(q.slots, q.running), running: q.running })).filter((g) => g.slots > 0);
}

function Slots({ supervisor }: { supervisor: Supervisor }) {
	const groups = slotGroups(supervisor);
	const total = groups.reduce((n, g) => n + g.slots, 0);
	if (total === 0) {
		return null;
	}
	if (total > mostSquares) {
		const running = groups.reduce((n, g) => n + g.running, 0);

		return (
			<div aria-hidden="true" className="qg-meter max-w-80">
				<div className="qg-meter-fill" style={{ width: `${(running / total) * 100}%` }} />
			</div>
		);
	}

	return (
		<div aria-hidden="true" className="flex flex-wrap gap-x-3 gap-y-2">
			{groups.map((group) => (
				<div key={group.key} className="qg-slots" data-paused={supervisor.paused}>
					{Array.from({ length: group.slots }, (_, i) => (
						<span key={i} className="qg-slot" data-on={i < group.running} />
					))}
				</div>
			))}
		</div>
	);
}

// A worker applies a pause a moment after it is requested.
function pauseLabel(s: Supervisor): string {
	if (s.pause_requested !== s.paused) {
		return s.pause_requested ? 'Pausing…' : 'Continuing…';
	}

	return s.paused ? 'Continue' : 'Pause';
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
			await refresh();
			setPending(false);
		}
	}

	const terminate = () => {
		if (window.confirm('Stop every queue-go process? They only come back if a process manager restarts them.')) {
			void act(terminateSupervisors);
		}
	};

	const actions: ReactNode = data && (
		<div className="flex flex-wrap gap-2">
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
					queue-go is not running. Start it with the <span className="qg-mono whitespace-nowrap">queue-go</span> command if you use
					queue-go's workers.
				</Empty>
			)}
			{data?.processes.map((process) => (
				<div key={process.name} className="mb-4 last:mb-0">
					<h3 className="qg-h3 qg-mono mb-1.5">{process.name}</h3>
					<ul className="qg-panel">
						{process.supervisors.map((s) => (
							<li
								key={s.name}
								className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-5 gap-y-2.5 border-t-2 border-(--qg-line-soft) px-[1.125rem] py-3.5 first:border-t-0 sm:grid-cols-[11.5rem_minmax(0,1fr)_auto]"
							>
								<div className="min-w-0">
									<p className="qg-mono truncate text-[0.9375rem] font-bold" title={s.name}>
										{s.name}
									</p>
									<p className="qg-muted text-xs">
										<span className="qg-mono text-xs">{s.connection}</span> · {s.balance} · max jobs {s.max_jobs}
									</p>
								</div>
								<div className="col-span-2 row-start-2 min-w-0 sm:col-span-1 sm:row-start-auto">
									<Slots supervisor={s} />
									<p className="qg-num qg-muted mt-1.5 text-xs">{s.paused ? <Badge value="paused" /> : queueSummary(s) || dash}</p>
								</div>
								<Button
									busy={s.pause_requested !== s.paused}
									disabled={pending || data.paused}
									onClick={() => act(() => (s.paused ? continueSupervisors(s.name) : pauseSupervisors(s.name)))}
								>
									{pauseLabel(s)}
									<span className="sr-only"> {s.name}</span>
								</Button>
							</li>
						))}
					</ul>
				</div>
			))}
		</Section>
	);
}
