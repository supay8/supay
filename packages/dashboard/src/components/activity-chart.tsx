import { useId, useState } from "react"
import {
  Area,
  AreaChart,
  Brush,
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts"
import type { TooltipContentProps } from "recharts"
import { RotateCcw } from "lucide-react"
import { chartTime, usageMS, usageNumber, usageTime } from "../lib/api-usage"
import { Button } from "./ui/button"

export interface ChartSeries {
  label: string
  values: (number | null)[]
  color: string
  dashed?: boolean
}

export interface ChartInterval {
  startIndex: number
  endIndex: number
}

export function Sparkline({
  values,
  color = "var(--muted)",
}: {
  values: (number | null)[]
  color?: string
}) {
  if (!values.some((value) => value != null)) return null
  return (
    <div className="h-9 w-24" aria-hidden="true">
      <AreaChart
        width={96}
        height={36}
        data={values.map((value) => ({ value }))}
        margin={{ top: 4, bottom: 4, left: 3, right: 3 }}
        accessibilityLayer={false}
      >
        <Area
          dataKey="value"
          type="monotone"
          stroke={color}
          strokeWidth={1.5}
          fill={color}
          fillOpacity={0.06}
          connectNulls={false}
          dot={
            values.filter((value) => value != null).length === 1
              ? { r: 2, fill: color, strokeWidth: 0 }
              : false
          }
          isAnimationActive={false}
        />
      </AreaChart>
    </div>
  )
}

type ChartPoint = { at: string; band: [number, number] | null } & Record<
  string,
  string | number | [number, number] | null
>

function TimeTooltip({
  active,
  label,
  points,
  series,
  hidden,
  unit,
}: Pick<TooltipContentProps, "active" | "label"> & {
  points: ChartPoint[]
  series: ChartSeries[]
  hidden: string[]
  unit: string
}) {
  const point = points.find((item) => item.at === label)
  if (!active || !point) return null
  const format = (value: number | null) =>
    value == null
      ? "Sin medición"
      : unit === "ms"
        ? usageMS(value)
        : usageNumber(value)
  const total = Number(point.s0)
  const errors = Number(point.s1)
  return (
    <div
      role="status"
      className="min-w-48 rounded-lg border bg-popover px-3.5 py-3 text-xs shadow-lg"
    >
      <p className="mb-3 font-medium">{usageTime(point.at)}</p>
      <div className="grid gap-2.5">
        {series.map(
          (item, index) =>
            !hidden.includes(item.label) && (
              <div key={item.label} className="flex items-center gap-2">
                <span
                  className="size-2 rounded-sm"
                  style={{ background: item.color }}
                />
                <span className="flex-1 text-muted-foreground">
                  {item.label}
                </span>
                <span className="pl-5 font-medium tabular-nums">
                  {format(point[`s${index}`] as number | null)}
                </span>
              </div>
            )
        )}
      </div>
      {!unit && total > 0 && (
        <p className="mt-3 border-t pt-2.5 text-muted-foreground">
          {new Intl.NumberFormat("es-BO", { maximumFractionDigits: 1 }).format(
            (errors / total) * 100
          )}
          % de solicitudes con error
        </p>
      )}
    </div>
  )
}

/** Recharts handles drawing and interaction; both charts share the selected interval. */
export function ActivityChart({
  title,
  description,
  times,
  series,
  range,
  unit = "",
  emptyMessage,
  syncId,
  zoomable = false,
  selection,
  onSelectionChange,
}: {
  title: string
  description: string
  times: string[]
  series: ChartSeries[]
  range: string
  unit?: string
  emptyMessage?: string
  syncId?: string
  zoomable?: boolean
  selection: ChartInterval
  onSelectionChange?: (interval: ChartInterval) => void
}) {
  const id = useId().replace(/:/g, "")
  const [hidden, setHidden] = useState<string[]>([])
  const hasData =
    !emptyMessage &&
    series.some((item) => item.values.some((value) => value != null))
  const zoomed =
    zoomable &&
    (selection.startIndex > 0 || selection.endIndex < times.length - 1)
  const points: ChartPoint[] = times.map((at, index) => {
    const low = series[0]?.values[index]
    const high = series[1]?.values[index]
    return {
      at,
      band: unit && low != null && high != null ? [low, high] : null,
      ...Object.fromEntries(
        series.map((item, seriesIndex) => [
          `s${seriesIndex}`,
          item.values[index] ?? null,
        ])
      ),
    }
  })
  const toggle = (label: string) =>
    setHidden((current) =>
      current.includes(label)
        ? current.filter((item) => item !== label)
        : current.length < series.length - 1
          ? [...current, label]
          : current
    )
  return (
    <section
      className="min-w-0 overflow-hidden rounded-xl border bg-card"
      aria-label={title}
    >
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 px-5 pt-5">
        <div>
          <h2 className="text-sm font-medium">{title}</h2>
          <p className="mt-1 text-xs text-muted-foreground">{description}</p>
        </div>
        <div className="flex flex-wrap items-center gap-1">
          {series.map((item) => (
            <button
              key={item.label}
              type="button"
              aria-label={`Mostrar ${item.label} en ${title}`}
              aria-pressed={!hidden.includes(item.label)}
              onClick={() => toggle(item.label)}
              className="inline-flex items-center gap-2 rounded-md px-2 py-1 text-[11px] text-muted-foreground outline-none hover:bg-surface focus-visible:ring-2 focus-visible:ring-ring aria-[pressed=false]:opacity-40"
            >
              <span
                className="h-2 w-2 rounded-full"
                style={{ background: item.color }}
              />
              {item.label}
            </button>
          ))}
          {zoomed && (
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={`Restablecer intervalo de ${title}`}
              onClick={() =>
                onSelectionChange?.({
                  startIndex: 0,
                  endIndex: times.length - 1,
                })
              }
            >
              <RotateCcw className="size-3.5" />
            </Button>
          )}
        </div>
      </div>
      {hasData ? (
        <>
          <div className="mt-5 h-72 pr-4 pl-1 sm:h-80">
            <ResponsiveContainer
              width="100%"
              height="100%"
              minWidth={0}
              debounce={40}
            >
              <ComposedChart
                data={
                  zoomable
                    ? points
                    : points.slice(selection.startIndex, selection.endIndex + 1)
                }
                syncId={syncId}
                syncMethod="value"
                margin={{ top: 10, right: 12, bottom: 0, left: 0 }}
                aria-label={`Explorar ${title}`}
              >
                <defs>
                  {series.map((item, index) => (
                    <linearGradient
                      key={item.label}
                      id={`${id}-${index}`}
                      x1="0"
                      y1="0"
                      x2="0"
                      y2="1"
                    >
                      <stop
                        offset="0%"
                        stopColor={item.color}
                        stopOpacity={0.22}
                      />
                      <stop
                        offset="100%"
                        stopColor={item.color}
                        stopOpacity={0.01}
                      />
                    </linearGradient>
                  ))}
                </defs>
                <CartesianGrid
                  vertical={false}
                  stroke="var(--border)"
                  strokeDasharray="3 4"
                  strokeOpacity={0.7}
                />
                <XAxis
                  dataKey="at"
                  tickFormatter={(value: string) => chartTime(value, range)}
                  axisLine={false}
                  tickLine={false}
                  minTickGap={40}
                  tickMargin={12}
                  height={40}
                  tick={{ fill: "var(--muted)", fontSize: 10 }}
                />
                <YAxis
                  width={64}
                  axisLine={false}
                  tickLine={false}
                  tickMargin={10}
                  allowDecimals={!!unit}
                  tickCount={4}
                  tickFormatter={(value: number) =>
                    unit
                      ? usageMS(value).replace(" ", "\u00a0")
                      : new Intl.NumberFormat("es-BO", {
                          notation: "compact",
                        }).format(value)
                  }
                  tick={{ fill: "var(--muted)", fontSize: 10 }}
                  domain={[0, (maximum: number) => Math.max(1, maximum)]}
                />
                <Tooltip
                  content={(props) => (
                    <TimeTooltip
                      {...props}
                      points={points}
                      series={series}
                      hidden={hidden}
                      unit={unit}
                    />
                  )}
                  filterNull={false}
                  cursor={{
                    stroke: "var(--muted)",
                    strokeWidth: 1,
                    strokeDasharray: "3 3",
                  }}
                  isAnimationActive={false}
                />
                {unit && hidden.length === 0 && (
                  <Area
                    dataKey="band"
                    type="monotone"
                    fill={`url(#${id}-1)`}
                    stroke="none"
                    connectNulls={false}
                    isAnimationActive={false}
                    tooltipType="none"
                  />
                )}
                {series.map((item, index) =>
                  !unit && index === 0 ? (
                    <Area
                      key={item.label}
                      name={item.label}
                      dataKey={`s${index}`}
                      type="monotone"
                      stroke={item.color}
                      strokeWidth={2}
                      fill={`url(#${id}-${index})`}
                      connectNulls={false}
                      hide={hidden.includes(item.label)}
                      activeDot={{
                        r: 5,
                        stroke: "var(--card)",
                        strokeWidth: 3,
                      }}
                      isAnimationActive={false}
                    />
                  ) : (
                    <Line
                      key={item.label}
                      name={item.label}
                      dataKey={`s${index}`}
                      type="monotone"
                      stroke={item.color}
                      strokeWidth={unit && index === 1 ? 2.5 : 2}
                      strokeDasharray={item.dashed ? "4 4" : undefined}
                      dot={
                        unit
                          ? {
                              r: 3,
                              fill: item.color,
                              stroke: "var(--card)",
                              strokeWidth: 2,
                            }
                          : false
                      }
                      connectNulls={false}
                      hide={hidden.includes(item.label)}
                      activeDot={{
                        r: 5,
                        stroke: "var(--card)",
                        strokeWidth: 3,
                      }}
                      isAnimationActive={false}
                    />
                  )
                )}
                {zoomable && times.length > 2 && (
                  <Brush
                    dataKey="at"
                    ariaLabel={`Seleccionar intervalo de ${title}`}
                    startIndex={selection.startIndex}
                    endIndex={selection.endIndex}
                    onChange={(next) =>
                      onSelectionChange?.({
                        startIndex: next.startIndex ?? 0,
                        endIndex: next.endIndex ?? times.length - 1,
                      })
                    }
                    height={30}
                    travellerWidth={8}
                    stroke="var(--border)"
                    fill="var(--surface)"
                    tickFormatter={(value: string) => chartTime(value, range)}
                  >
                    <AreaChart>
                      <Area
                        dataKey="s0"
                        stroke="var(--primary)"
                        fill="var(--primary)"
                        fillOpacity={0.08}
                        isAnimationActive={false}
                      />
                    </AreaChart>
                  </Brush>
                )}
              </ComposedChart>
            </ResponsiveContainer>
          </div>
          <p className="flex flex-wrap items-center justify-between gap-1 px-5 py-3 text-[10px] text-muted-foreground">
            <span>
              {range === "24h" ? "Por hora" : "Por día"} · Hora de Bolivia
            </span>
            <span>
              {zoomable
                ? "Arrastra los extremos para ampliar un intervalo"
                : "p50: mediana · p95: el 95% responde en este tiempo o menos"}
            </span>
          </p>
        </>
      ) : (
        <div className="m-5 grid h-48 place-items-center rounded-lg bg-surface/50 px-6 text-center text-xs text-muted-foreground">
          {emptyMessage ?? "Sin mediciones en este período"}
        </div>
      )}
    </section>
  )
}
