import { useEffect, useRef, useState, type KeyboardEvent } from 'react';

export interface ChartGeometry {
	max: number;
	top: number;
	baseline: number;
	dots: ({ x: number; y: number } | null)[];
	lines: string[];
}

const inset = 6;

function size(n: number): number {
	return Number.isFinite(n) && n > 0 ? n : 0;
}

// chartGeometry places values in a width × height box: x spreads the slots
// evenly (one slot sits in the middle), y runs from 0 at the baseline to max
// at the top. A null is a gap that breaks the line; a run of one value is
// left to its dot.
export function chartGeometry(values: (number | null)[], width: number, height: number): ChartGeometry {
	const w = size(width);
	const h = size(height);
	const clean = values.map((v) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, v) : null));
	const largest = clean.reduce<number>((m, v) => (v !== null && v > m ? v : m), 0);
	const max = largest > 0 ? largest : 1;

	const left = Math.min(inset, w / 2);
	const right = Math.max(left, w - inset);
	const top = Math.min(inset, h / 2);
	const baseline = Math.max(top, h - inset);
	const n = clean.length;

	const dots = clean.map((v, i) =>
		v === null
			? null
			: {
					x: n === 1 ? w / 2 : left + ((right - left) * i) / (n - 1),
					y: baseline - ((baseline - top) * v) / max,
				},
	);

	const lines: string[] = [];
	let run: { x: number; y: number }[] = [];
	for (const dot of [...dots, null]) {
		if (dot) {
			run.push(dot);
			continue;
		}
		if (run.length > 1) {
			lines.push(run.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(' '));
		}
		run = [];
	}

	return { max, top, baseline, dots, lines };
}

function when(time: string): string {
	return new Date(time).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

const gutter = 64;
const plotHeight = 150;
const axisHeight = 22;

export function Chart({ title, points, format }: { title: string; points: { time: string; value: number | null }[]; format: (value: number) => string }) {
	const box = useRef<HTMLDivElement>(null);
	const [width, setWidth] = useState(600);
	const [hovered, setHovered] = useState<number | null>(null);
	const [focused, setFocused] = useState<number | null>(null);
	const [rover, setRover] = useState<number | null>(null);

	useEffect(() => {
		const el = box.current;
		if (!el) {
			return;
		}
		const observer = new ResizeObserver(() => setWidth(el.clientWidth));
		observer.observe(el);
		setWidth(el.clientWidth);

		return () => observer.disconnect();
	}, []);

	const plotWidth = Math.max(0, width - gutter);
	const values = points.map((p) => p.value);
	const geo = chartGeometry(values, plotWidth, plotHeight);
	const filled = geo.dots.flatMap((d, i) => (d ? [i] : []));
	const tabStop = rover !== null && geo.dots[rover] ? rover : (filled[filled.length - 1] ?? null);
	const active = focused ?? hovered;
	const activePoint = active !== null && geo.dots[active] ? points[active] : null;

	const moveTo = (index: number | undefined) => {
		if (index === undefined) {
			return;
		}
		setRover(index);
		box.current?.querySelector<SVGCircleElement>(`[data-index="${index}"]`)?.focus();
	};
	const onKeyDown = (event: KeyboardEvent<SVGCircleElement>, index: number) => {
		const at = filled.indexOf(index);
		const targets: Record<string, number | undefined> = {
			ArrowRight: filled[at + 1],
			ArrowLeft: filled[at - 1],
			Home: filled[0],
			End: filled[filled.length - 1],
		};
		if (event.key in targets) {
			event.preventDefault();
			moveTo(targets[event.key]);
		}
	};

	const first = points[0];
	const last = points[points.length - 1];

	return (
		<figure className="qg-panel px-[1.125rem] py-4">
			<div className="mb-2 flex min-h-5 flex-wrap items-center justify-between gap-x-4 gap-y-1">
				<figcaption className="text-base font-extrabold">{title}</figcaption>
				<p aria-hidden="true" className="qg-num min-h-5 font-semibold">
					{activePoint && activePoint.value !== null && (
						<>
							<span className="qg-muted font-normal">{when(activePoint.time)}</span> {format(activePoint.value)}
						</>
					)}
				</p>
			</div>
			<div ref={box} className="relative">
				<svg width={width} height={plotHeight + axisHeight} className="block max-w-full overflow-visible text-xs" role="group" aria-label={title}>
					<g aria-hidden="true" className="qg-chart-axis">
						<text x={gutter - 8} y={geo.top} textAnchor="end" dominantBaseline="middle">
							{format(geo.max)}
						</text>
						<text x={gutter - 8} y={geo.baseline} textAnchor="end" dominantBaseline="middle">
							{format(0)}
						</text>
						{first && points.length === 1 && (
							<text x={gutter + plotWidth / 2} y={plotHeight + axisHeight - 4} textAnchor="middle">
								{when(first.time)}
							</text>
						)}
						{first && last && points.length > 1 && (
							<>
								<text x={gutter} y={plotHeight + axisHeight - 4} textAnchor="start">
									{when(first.time)}
								</text>
								<text x={gutter + plotWidth} y={plotHeight + axisHeight - 4} textAnchor="end">
									{when(last.time)}
								</text>
							</>
						)}
					</g>
					<g transform={`translate(${gutter} 0)`}>
						<g aria-hidden="true" className="qg-chart-rule" strokeWidth={2}>
							<line x1={0} x2={plotWidth} y1={geo.top} y2={geo.top} strokeDasharray="2 6" strokeLinecap="round" />
							<line x1={0} x2={plotWidth} y1={geo.baseline} y2={geo.baseline} />
						</g>
						{geo.lines.map((d, i) => (
							<path key={i} d={d} fill="none" strokeWidth={3} strokeLinejoin="round" strokeLinecap="round" aria-hidden="true" className="qg-chart-line" />
						))}
						{geo.dots.map((dot, i) => {
							const point = points[i];
							if (!dot || !point || point.value === null) {
								return null;
							}

							return (
								<g key={i}>
									<circle cx={dot.x} cy={dot.y} r={10} fill="transparent" aria-hidden="true" onMouseEnter={() => setHovered(i)} onMouseLeave={() => setHovered(null)} />
									{focused === i && <circle cx={dot.x} cy={dot.y} r={8} fill="none" strokeWidth={3} className="qg-chart-ring" aria-hidden="true" />}
									<circle
										data-index={i}
										cx={dot.x}
										cy={dot.y}
										r={hovered === i || focused === i ? 5 : 3.5}
										tabIndex={i === tabStop ? 0 : -1}
										role="img"
										aria-label={`${when(point.time)}: ${format(point.value)}`}
										onFocus={() => {
											setFocused(i);
											setRover(i);
										}}
										onBlur={() => setFocused(null)}
										onMouseEnter={() => setHovered(i)}
										onMouseLeave={() => setHovered(null)}
										onKeyDown={(event) => onKeyDown(event, i)}
										className="qg-chart-dot"
										strokeWidth={1.5}
									/>
								</g>
							);
						})}
					</g>
				</svg>
				{filled.length === 0 && (
					<p className="qg-muted absolute inset-x-0 top-0 flex items-center justify-center" style={{ height: plotHeight, paddingLeft: gutter }}>
						No data in this period.
					</p>
				)}
			</div>
			<table className="sr-only">
				<caption>{title}</caption>
				<thead>
					<tr>
						<th scope="col">Time</th>
						<th scope="col">Value</th>
					</tr>
				</thead>
				<tbody>
					{points.map((p, i) => (
						<tr key={i}>
							<td>{when(p.time)}</td>
							<td>{p.value === null || !Number.isFinite(p.value) ? 'No data' : format(p.value)}</td>
						</tr>
					))}
				</tbody>
			</table>
		</figure>
	);
}
