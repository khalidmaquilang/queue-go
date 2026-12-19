import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import type { BatchStatus, Outcome, Status } from './api';

type BadgeValue = Status | Outcome | BatchStatus | 'paused';

const badgeHues: Record<BadgeValue, string | undefined> = {
	pending: undefined,
	delayed: 'yellow',
	running: 'blue',
	completed: 'green',
	succeeded: 'green',
	failed: 'berry',
	retrying: 'yellow',
	released: undefined,
	deleted: undefined,
	debounced: undefined,
	finished: 'green',
	cancelled: undefined,
	gone: undefined,
	paused: 'yellow',
	'missing models': 'berry',
};

export function Badge({ value }: { value: BadgeValue }) {
	return (
		<span className="qg-badge" data-hue={badgeHues[value]}>
			{value}
		</span>
	);
}

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });

const units: [Intl.RelativeTimeFormatUnit, number][] = [
	['day', 86_400_000],
	['hour', 3_600_000],
	['minute', 60_000],
	['second', 1000],
];

function ago(date: Date): string {
	const diff = date.getTime() - Date.now();
	for (const [unit, ms] of units) {
		if (Math.abs(diff) >= ms || unit === 'second') {
			return relative.format(Math.round(diff / ms), unit);
		}
	}

	return '';
}

export const dash = <span className="qg-muted">—</span>;

export function Time({ value }: { value: string | null }) {
	if (!value) {
		return dash;
	}
	const date = new Date(value);

	return (
		<time dateTime={value} title={date.toLocaleString()} className="whitespace-nowrap">
			{ago(date)}
		</time>
	);
}

export function duration(ms: number): string {
	if (ms < 1000) {
		return `${Math.max(0, Math.round(ms))} ms`;
	}
	if (ms < 60_000) {
		return `${(ms / 1000).toFixed(1)} s`;
	}
	const minutes = Math.floor(ms / 60_000);
	if (minutes < 60) {
		return `${minutes} m ${Math.floor((ms % 60_000) / 1000)} s`;
	}

	return `${Math.floor(minutes / 60)} h ${minutes % 60} m`;
}

// shortName drops the module path, which is the same for most of an
// application's jobs and pushes the part that differs off screen.
export function shortName(name: string): string {
	return name.slice(name.lastIndexOf('/') + 1);
}

export function Section({ title, actions, children }: { title: string; actions?: ReactNode; children: ReactNode }) {
	return (
		<section className="mb-10">
			<div className="mb-3 flex min-h-9 flex-wrap items-center justify-between gap-x-4 gap-y-2">
				<h2 className="qg-h2">{title}</h2>
				{actions}
			</div>
			{children}
		</section>
	);
}

export function Table({ head, stack = false, children }: { head: string[]; stack?: boolean; children: ReactNode }) {
	return (
		<div className="qg-panel qg-table-wrap">
			<table className="qg-table" data-stack={stack || undefined}>
				<thead>
					<tr>
						{head.map((h) => (
							<th key={h} scope="col">
								{h}
							</th>
						))}
					</tr>
				</thead>
				<tbody>{children}</tbody>
			</table>
		</div>
	);
}

export function Empty({ children }: { children: ReactNode }) {
	return <div className="qg-empty">{children}</div>;
}

export function Loading() {
	return (
		<div role="status" className="qg-muted px-4 py-8 text-center">
			Loading…
		</div>
	);
}

export function ErrorNotice({ error }: { error: Error }) {
	return (
		<div role="alert" className="qg-notice mb-3" data-tone="error">
			{error.message}
		</div>
	);
}

export function Notice({ ok, onDismiss, children }: { ok: boolean; onDismiss: () => void; children: ReactNode }) {
	return (
		<div role="status" className="qg-notice mb-3" data-tone={ok ? 'ok' : 'error'}>
			<span>{children}</span>
			<button type="button" onClick={onDismiss} className="qg-text-btn">
				Dismiss
			</button>
		</div>
	);
}

export function Button({
	kind = 'plain',
	busy = false,
	disabled = false,
	onClick,
	children,
}: {
	kind?: 'plain' | 'danger' | 'primary';
	busy?: boolean;
	disabled?: boolean;
	onClick: () => void;
	children: ReactNode;
}) {
	return (
		<button type="button" disabled={busy || disabled} aria-busy={busy} onClick={onClick} className="qg-btn" data-kind={kind}>
			{children}
		</button>
	);
}

export function ProgressBar({ value, label }: { value: number; label: string }) {
	const percent = Math.min(100, Math.max(0, Math.round(value)));

	return (
		<div className="flex items-center gap-2">
			<div
				role="progressbar"
				aria-label={label}
				aria-valuenow={percent}
				aria-valuemin={0}
				aria-valuemax={100}
				className="qg-meter w-36"
			>
				<div className="qg-meter-fill" style={{ width: `${percent}%` }} />
			</div>
			<span className="qg-num font-semibold">{percent}%</span>
		</div>
	);
}

export function Pager({
	page,
	perPage,
	shown,
	total,
	onPage,
}: {
	page: number;
	perPage: number;
	shown: number;
	total: number;
	onPage: (page: number) => void;
}) {
	const offset = (page - 1) * perPage;

	return (
		<nav aria-label="Pages" className="qg-muted qg-num mt-3 flex items-center justify-between gap-2">
			<span>{shown > 0 ? `${offset + 1}–${offset + shown} of ${total}` : `Page ${page}, ${total} in total`}</span>
			<div className="flex gap-2">
				<button
					type="button"
					disabled={page <= 1}
					onClick={() => onPage(page - 1)}
					className="qg-btn"
				>
					Previous
				</button>
				<button
					type="button"
					disabled={page * perPage >= total}
					onClick={() => onPage(page + 1)}
					className="qg-btn"
				>
					Next
				</button>
			</div>
		</nav>
	);
}

type TagPath = '/pending' | '/completed' | '/failed';

export function tagHref(path: TagPath, tag: string): string {
	return tag ? `#${path}?tag=${encodeURIComponent(tag)}` : `#${path}`;
}

// Changing the tag or the screen remounts the form, so the box submitted from takes focus on the next mount.
let refocus = false;

export function TagFilter({ path, tag }: { path: TagPath; tag: string }) {
	const [value, setValue] = useState(tag);
	const input = useRef<HTMLInputElement>(null);

	useEffect(() => {
		if (refocus) {
			refocus = false;
			input.current?.focus();
		}
	}, []);

	function submit(event: FormEvent) {
		event.preventDefault();
		const next = value.trim();
		refocus = next !== tag || !window.location.hash.startsWith(`#${path}`);
		window.location.hash = tagHref(path, next);
	}

	return (
		<form onSubmit={submit} className="mb-3 flex flex-wrap items-center gap-2">
			<label htmlFor="tag-filter" className="font-bold">
				Tag
			</label>
			<input
				id="tag-filter"
				ref={input}
				type="text"
				value={value}
				onChange={(event) => setValue(event.target.value)}
				className="qg-input w-56 max-w-full"
			/>
			<button type="submit" className="qg-btn">
				Filter
			</button>
			{tag && (
				<a href={tagHref(path, '')} className="qg-link" data-underline="true">
					Clear
				</a>
			)}
		</form>
	);
}
