import { useCallback, useEffect, useRef, useState } from 'react';

export interface Polled<T> {
	data: T | null;
	error: Error | null;
	refresh: () => void;
}

// usePolling calls fn now and every interval ms while the tab is visible, and
// again whenever fn changes, so callers memoise fn on what it fetches.
export function usePolling<T>(fn: () => Promise<T>, interval: number): Polled<T> {
	const [data, setData] = useState<T | null>(null);
	const [error, setError] = useState<Error | null>(null);
	const latest = useRef(0);
	const fnRef = useRef(fn);

	const load = useCallback(() => {
		const call = ++latest.current;
		fnRef.current().then(
			(result) => {
				if (call === latest.current) {
					setData(result);
					setError(null);
				}
			},
			(err: unknown) => {
				if (call === latest.current) {
					setError(err instanceof Error ? err : new Error(String(err)));
				}
			},
		);
	}, []);

	useEffect(() => {
		fnRef.current = fn;
		setData(null);
		setError(null);
		load();

		let timer: number | undefined;
		const start = () => {
			window.clearInterval(timer);
			timer = window.setInterval(load, interval);
		};
		const onVisibility = () => {
			if (document.hidden) {
				window.clearInterval(timer);
			} else {
				load();
				start();
			}
		};
		if (!document.hidden) {
			start();
		}
		document.addEventListener('visibilitychange', onVisibility);

		return () => {
			window.clearInterval(timer);
			document.removeEventListener('visibilitychange', onVisibility);
			latest.current++;
		};
	}, [fn, interval, load]);

	return { data, error, refresh: load };
}
