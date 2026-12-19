import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import type { BatchStatus, Outcome, Status } from './api';

const badgeColours: Record<Status | Outcome | BatchStatus | 'paused', string> = {
	pending: 'bg-slate-100 text-slate-700 ring-slate-300 dark:bg-slate-800 dark:text-slate-200 dark:ring-slate-600',
	delayed: 'bg-amber-50 text-amber-800 ring-amber-300 dark:bg-amber-950 dark:text-amber-200 dark:ring-amber-700',
	running: 'bg-sky-50 text-sky-800 ring-sky-300 dark:bg-sky-950 dark:text-sky-200 dark:ring-sky-700',
	completed: 'bg-emerald-50 text-emerald-800 ring-emerald-300 dark:bg-emerald-950 dark:text-emerald-200 dark:ring-emerald-700',
	succeeded: 'bg-emerald-50 text-emerald-800 ring-emerald-300 dark:bg-emerald-950 dark:text-emerald-200 dark:ring-emerald-700',
	failed: 'bg-red-50 text-red-800 ring-red-300 dark:bg-red-950 dark:text-red-200 dark:ring-red-700',
	retrying: 'bg-orange-50 text-orange-800 ring-orange-300 dark:bg-orange-950 dark:text-orange-200 dark:ring-orange-700',
	released: 'bg-violet-50 text-violet-800 ring-violet-300 dark:bg-violet-950 dark:text-violet-200 dark:ring-violet-700',
	deleted: 'bg-zinc-100 text-zinc-700 ring-zinc-300 dark:bg-zinc-800 dark:text-zinc-300 dark:ring-zinc-600',
	debounced: 'bg-zinc-100 text-zinc-700 ring-zinc-300 dark:bg-zinc-800 dark:text-zinc-300 dark:ring-zinc-600',
	finished: 'bg-emerald-50 text-emerald-800 ring-emerald-300 dark:bg-emerald-950 dark:text-emerald-200 dark:ring-emerald-700',
	cancelled: 'bg-zinc-100 text-zinc-700 ring-zinc-300 dark:bg-zinc-800 dark:text-zinc-300 dark:ring-zinc-600',
	gone: 'bg-zinc-100 text-zinc-700 ring-zinc-300 dark:bg-zinc-800 dark:text-zinc-300 dark:ring-zinc-600',
	paused: 'bg-amber-50 text-amber-800 ring-amber-300 dark:bg-amber-950 dark:text-amber-200 dark:ring-amber-700',
	'missing models': 'bg-fuchsia-50 text-fuchsia-800 ring-fuchsia-300 dark:bg-fuchsia-950 dark:text-fuchsia-200 dark:ring-fuchsia-700',
};

export function Badge({ value }: { value: Status | Outcome | BatchStatus | 'paused' }) {
	const colours = badgeColours[value] ?? badgeColours.pending;

	return (
		<span className={`inline-flex items-center rounded px-1.5 py-0.5 text-xs font-medium whitespace-nowrap ring-1 ring-inset ${colours}`}>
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

export const dash = <span className="text-slate-400 dark:text-slate-500">—</span>;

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
		<section className="mb-8">
			<div className="mb-3 flex flex-wrap items-center justify-between gap-2">
				<h2 className="text-lg font-semibold">{title}</h2>
				{actions}
			</div>
			{children}
		</section>
	);
}

export function Table({ head, children }: { head: string[]; children: ReactNode }) {
	return (
		<div className="overflow-x-auto rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
			<table className="w-full text-left text-sm">
				<thead className="border-b border-slate-200 bg-slate-50 text-xs text-slate-500 uppercase dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400">
					<tr>
						{head.map((h) => (
							<th key={h} scope="col" className="px-3 py-2 font-medium whitespace-nowrap">
								{h}
							</th>
						))}
					</tr>
				</thead>
				<tbody className="divide-y divide-slate-100 dark:divide-slate-800">{children}</tbody>
			</table>
		</div>
	);
}

export const cell = 'px-3 py-2 align-top';

export function Empty({ children }: { children: ReactNode }) {
	return (
		<div className="rounded-lg border border-dashed border-slate-300 px-4 py-8 text-center text-sm text-slate-500 dark:border-slate-700 dark:text-slate-400">
			{children}
		</div>
	);
}

export function Loading() {
	return (
		<div role="status" className="px-4 py-8 text-center text-sm text-slate-500 dark:text-slate-400">
			Loading…
		</div>
	);
}

export function ErrorNotice({ error }: { error: Error }) {
	return (
		<div role="alert" className="mb-3 rounded-lg border border-red-300 bg-red-50 px-4 py-3 text-sm text-red-800 dark:border-red-800 dark:bg-red-950 dark:text-red-200">
			{error.message}
		</div>
	);
}

const buttonStyles = {
	plain: 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:bg-slate-700',
	danger: 'border-red-300 bg-white text-red-700 hover:bg-red-50 dark:border-red-800 dark:bg-slate-800 dark:text-red-300 dark:hover:bg-red-950',
	primary: 'border-blue-600 bg-blue-600 text-white hover:bg-blue-700 dark:border-blue-500 dark:bg-blue-600 dark:hover:bg-blue-500',
};

export function Button({
	kind = 'plain',
	busy = false,
	disabled = false,
	onClick,
	children,
}: {
	kind?: keyof typeof buttonStyles;
	busy?: boolean;
	disabled?: boolean;
	onClick: () => void;
	children: ReactNode;
}) {
	return (
		<button
			type="button"
			disabled={busy || disabled}
			aria-busy={busy}
			onClick={onClick}
			className={`rounded border px-2 py-1 text-xs font-medium whitespace-nowrap disabled:opacity-60 ${busy ? 'disabled:cursor-wait' : 'disabled:cursor-not-allowed'} ${buttonStyles[kind]}`}
		>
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
				className="h-2 w-32 overflow-hidden rounded bg-slate-200 dark:bg-slate-700"
			>
				<div className="h-full bg-blue-600 dark:bg-blue-500" style={{ width: `${percent}%` }} />
			</div>
			<span className="tabular-nums">{percent}%</span>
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
		<nav aria-label="Pages" className="mt-3 flex items-center justify-between gap-2 text-sm text-slate-600 dark:text-slate-400">
			<span>{shown > 0 ? `${offset + 1}–${offset + shown} of ${total}` : `Page ${page}, ${total} in total`}</span>
			<div className="flex gap-2">
				<button
					type="button"
					disabled={page <= 1}
					onClick={() => onPage(page - 1)}
					className="rounded border border-slate-300 px-2 py-1 disabled:opacity-40 dark:border-slate-700"
				>
					Previous
				</button>
				<button
					type="button"
					disabled={page * perPage >= total}
					onClick={() => onPage(page + 1)}
					className="rounded border border-slate-300 px-2 py-1 disabled:opacity-40 dark:border-slate-700"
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
		<form onSubmit={submit} className="mb-3 flex flex-wrap items-center gap-2 text-sm">
			<label htmlFor="tag-filter" className="font-medium">
				Tag
			</label>
			<input
				id="tag-filter"
				ref={input}
				type="text"
				value={value}
				onChange={(event) => setValue(event.target.value)}
				className="rounded border border-slate-300 bg-white px-2 py-1 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
			/>
			<button type="submit" className={`rounded border px-2 py-1 text-xs font-medium ${buttonStyles.plain}`}>
				Filter
			</button>
			{tag && (
				<a href={tagHref(path, '')} className="text-blue-700 underline dark:text-blue-400">
					Clear
				</a>
			)}
		</form>
	);
}
