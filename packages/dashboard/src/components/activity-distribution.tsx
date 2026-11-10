import { useState } from "react"
import { Link } from "react-router-dom"
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from "recharts"
import { usageNumber } from "../lib/api-usage"

interface DistributionItem {
  label: string
  value: number
  color: string
  to?: string
}

function percentage(value: number, total: number) {
  const percent = (value / total) * 100
  return percent > 0 && percent < 0.1
    ? "<0,1%"
    : `${new Intl.NumberFormat("es-BO", { maximumFractionDigits: 1 }).format(percent)}%`
}

export function Distribution({
  items,
  empty,
  label = "Total",
}: {
  items: DistributionItem[]
  empty: string
  label?: string
}) {
  const [active, setActive] = useState<string | null>(null)
  const visible = items.filter((item) => item.value > 0)
  const total = visible.reduce((sum, item) => sum + item.value, 0)
  const current = visible.find((item) => item.label === active)
  if (!total)
    return <p className="px-5 py-10 text-xs text-muted-foreground">{empty}</p>
  return (
    <div className="flex flex-col items-center gap-x-6 gap-y-2 px-5 pt-2 pb-5 sm:flex-row">
      <div className="relative h-48 w-44 shrink-0">
        <ResponsiveContainer width="100%" height="100%" minWidth={0}>
          <PieChart
            aria-label={`Distribución: ${items.map((item) => `${item.label}: ${usageNumber(item.value)}`).join(", ")}`}
          >
            <Pie
              data={visible}
              dataKey="value"
              nameKey="label"
              innerRadius={59}
              outerRadius={78}
              paddingAngle={visible.length > 1 ? 2 : 0}
              cornerRadius={4}
              stroke="var(--card)"
              strokeWidth={2}
              onMouseEnter={(_, index) => setActive(visible[index].label)}
              onMouseLeave={() => setActive(null)}
              isAnimationActive={false}
            >
              {visible.map((item) => (
                <Cell
                  key={item.label}
                  fill={item.color}
                  fillOpacity={!active || item.label === active ? 1 : 0.25}
                />
              ))}
            </Pie>
            <Tooltip
              cursor={false}
              isAnimationActive={false}
              content={({ active: shown, payload }) => {
                const item = payload?.[0]?.payload as
                  DistributionItem | undefined
                return shown && item ? (
                  <div
                    role="status"
                    className="rounded-lg border bg-popover px-3 py-2 text-xs shadow-lg"
                  >
                    <p className="mb-1 text-muted-foreground">{item.label}</p>
                    <p className="font-medium tabular-nums">
                      {usageNumber(item.value)}{" "}
                      <span className="text-muted-foreground">
                        · {percentage(item.value, total)}
                      </span>
                    </p>
                  </div>
                ) : null
              }}
            />
          </PieChart>
        </ResponsiveContainer>
        <div
          className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-7 text-center"
          aria-hidden="true"
        >
          <span className="text-2xl font-semibold tracking-tight tabular-nums">
            {usageNumber(current?.value ?? total)}
          </span>
          <span className="mt-1 max-w-full text-[10px] leading-tight text-muted-foreground">
            {current?.label ?? label}
          </span>
        </div>
      </div>
      <ul className="w-full min-w-0 space-y-1">
        {visible.map((item) => (
          <li
            key={item.label}
            onMouseEnter={() => setActive(item.label)}
            onMouseLeave={() => setActive(null)}
            onFocus={() => setActive(item.label)}
            onBlur={() => setActive(null)}
          >
            {item.to ? (
              <Link
                to={item.to}
                className="flex items-center gap-2 rounded-md px-2 py-2 text-xs outline-none hover:bg-surface focus-visible:ring-2 focus-visible:ring-ring"
              >
                <LegendItem item={item} total={total} />
              </Link>
            ) : (
              <div className="flex items-center gap-2 rounded-md px-2 py-2 text-xs">
                <LegendItem item={item} total={total} />
              </div>
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}

function LegendItem({
  item,
  total,
}: {
  item: DistributionItem
  total: number
}) {
  return (
    <>
      <span
        className="size-2 shrink-0 rounded-sm"
        style={{ background: item.color }}
      />
      <span className="min-w-0 flex-1 text-muted-foreground">{item.label}</span>
      <span className="font-medium tabular-nums">
        {usageNumber(item.value)}
      </span>
      <span className="w-12 text-right tabular-nums text-muted-foreground">
        {percentage(item.value, total)}
      </span>
    </>
  )
}
