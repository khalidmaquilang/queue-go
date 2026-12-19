import { useCallback, useEffect, useRef, useState } from 'react';

export interface Polled<T> {
	data: T | null;
	error: Error | null;
	refresh: () => Promise<void>;
}

// usePolling calls fn now, then again interval ms after each call settles
// while the tab is visible, and at once whenever fn changes, so callers
// memoise fn on what it fetches. A call never starts while another of the
// same hook is running: it waits for that one to settle. The last data stays
// on screen while a changed fn loads. refresh resolves once a call started
// after it has settled, so never on data older than the refresh.
export function usePolling<T>(fn: () => Promise<T>, interval: number): Polled<T> {
	const [data, setData] = useState<T | null>(null);
	const [error, setError] = useState<Error | null>(null);
	const inflight = useRef<Promise<void> | null>(null);
	const poll = useRef<() => Promise<void>>(() => Promise.resolve());

	useEffect(() => {
		let stopped = false;
		let queued: Promise<void> | null = null;
		let timer: number | undefined;

		const schedule = () => {
			window.clearTimeout(timer);
			timer = document.hidden ? undefined : window.setTimeout(run, interval);
		};
		const run = (): Promise<void> => {
			window.clearTimeout(timer);
			timer = undefined;
			if (stopped) {
				return Promise.resolve();
			}
			if (queued) {
				return queued;
			}
			if (inflight.current) {
				queued = inflight.current.then(() => {
					queued = null;
					return run();
				});
				return queued;
			}
			const call = fn()
				.then(
					(result) => {
						if (!stopped) {
							setData(result);
							setError(null);
						}
					},
					(err: unknown) => {
						if (!stopped) {
							setError(err instanceof Error ? err : new Error(String(err)));
						}
					},
				)
				.finally(() => {
					inflight.current = null;
					if (!stopped && !queued) {
						schedule();
					}
				});
			inflight.current = call;

			return call;
		};
		const onVisibility = () => {
			if (document.hidden) {
				window.clearTimeout(timer);
				timer = undefined;
			} else {
				run();
			}
		};

		poll.current = run;
		run();
		document.addEventListener('visibilitychange', onVisibility);

		return () => {
			stopped = true;
			window.clearTimeout(timer);
			document.removeEventListener('visibilitychange', onVisibility);
		};
	}, [fn, interval]);

	const refresh = useCallback(() => poll.current(), []);

	return { data, error, refresh };
}
