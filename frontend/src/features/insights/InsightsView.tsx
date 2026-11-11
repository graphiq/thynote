import { useEffect, useMemo, useState } from 'preact/hooks';
import { Insights, message, type telemetry } from '../../lib/api';
import { toast } from '../../state/feedback';
import { Choice } from '../../ui/Controls';
import { Icon } from '../../ui/Icon';
import './insights.css';

type Period = '7' | '30' | '90';

export function InsightsView() {
  const [period, setPeriod] = useState<Period>('30');
  const [r, setR] = useState<telemetry.Report | null>(null);

  useEffect(() => {
    Insights.Report(Number(period)).then(setR).catch((e) => toast(message(e)));
  }, [period]);

  const exportAs = async (format: 'md' | 'json') => {
    try {
      const path = await Insights.Export(Number(period), format);
      if (path) toast('Report saved');
    } catch (e) {
      toast(message(e));
    }
  };

  return (
    <div class="view">
      <div class="view-inner">
        <div class="insights-head">
          <h1>Usage</h1>
          <Choice
            value={period}
            options={[
              { value: '7', label: '7 days' },
              { value: '30', label: '30 days' },
              { value: '90', label: '90 days' },
            ]}
            onChange={setPeriod}
          />
        </div>
        <p class="lede">How you've used thynote and how it performed. Computed on this device from local data only.</p>

        {r && (
          <div class="stagger">
            <div class="figures">
              <Figure value={r.notes.created} label="notes written" />
              <Figure value={r.notes.words} label="words in total" />
              <Figure value={r.tasks.open} label="open tasks" note={r.tasks.overdue ? `${r.tasks.overdue} overdue` : undefined} />
              <Figure value={r.agent.runs} label="assistant requests" />
            </div>

            <Activity days={Number(period)} data={r.activity ?? []} />

            {r.contexts && r.contexts.length > 0 && (
              <section>
                <h2>Where you wrote</h2>
                <ul class="bars">
                  {r.contexts.map((c) => (
                    <li key={c.name}>
                      <span>{c.name}</span>
                      <span class="bar" style={{ '--w': c.count / r.contexts[0].count } as any} />
                      <span class="muted">{c.count}</span>
                    </li>
                  ))}
                </ul>
                <p class="muted small">{r.notes.autoFiled} notes were filed automatically from your schedule.</p>
              </section>
            )}

            <section>
              <h2>Performance</h2>
              <table class="perf">
                <thead>
                  <tr>
                    <th />
                    <th>median</th>
                    <th>95th %</th>
                    <th>count</th>
                  </tr>
                </thead>
                <tbody>
                  <PerfRow name="Saving a note" l={r.performance.save} />
                  <PerfRow name="Searching" l={r.performance.search} />
                  <PerfRow name="Indexing for meaning" l={r.performance.index} />
                  <PerfRow name="Assistant request" l={r.performance.agent} />
                </tbody>
              </table>
              {r.search.queries > 0 && (
                <p class="muted small">{Math.round(r.search.semanticRate * 100)}% of searches were helped by semantic matching.</p>
              )}
            </section>

            <section>
              <h2>Assistant</h2>
              <dl class="facts">
                <dt>On cloud models</dt>
                <dd>
                  {r.agent.cloudRuns} of {r.agent.runs} requests
                </dd>
                <dt>Tokens</dt>
                <dd>
                  {r.agent.tokensIn.toLocaleString()} in · {r.agent.tokensOut.toLocaleString()} out
                </dd>
                <dt>Average steps</dt>
                <dd>{r.agent.avgSteps.toFixed(1)}</dd>
                <dt>Your approvals</dt>
                <dd>
                  {r.agent.approved} allowed · {r.agent.denied} declined
                </dd>
                {Object.keys(r.agent.byStatus ?? {}).length > 0 && (
                  <>
                    <dt>Outcomes</dt>
                    <dd>
                      {Object.entries(r.agent.byStatus)
                        .map(([k, v]) => `${v} ${k.replace('_', ' ')}`)
                        .join(' · ')}
                    </dd>
                  </>
                )}
              </dl>
            </section>

            {r.smartTasks.checks > 0 && (
              <section>
                <h2>Smarter task extraction</h2>
                <dl class="facts">
                  <dt>Checks</dt>
                  <dd>
                    {r.smartTasks.checks} ({r.smartTasks.cloud} on cloud models)
                  </dd>
                  <dt>Tokens</dt>
                  <dd>
                    {r.smartTasks.tokensIn.toLocaleString()} in · {r.smartTasks.tokensOut.toLocaleString()} out
                  </dd>
                  <dt>Tasks suggested</dt>
                  <dd>{r.smartTasks.found}</dd>
                </dl>
              </section>
            )}

            <section class="export">
              <h2>Take it with you</h2>
              <div class="export-actions">
                <button class="quiet-btn" data-strong onClick={() => void exportAs('md')}>
                  <Icon name="download" size={16} /> Markdown
                </button>
                <button class="quiet-btn" data-strong onClick={() => void exportAs('json')}>
                  <Icon name="download" size={16} /> JSON
                </button>
              </div>
              <p class="muted small">
                Scriptable too: <code>thynote report --days 30 --json</code>
              </p>
            </section>
          </div>
        )}
      </div>
    </div>
  );
}

function Figure({ value, label, note }: { value: number; label: string; note?: string }) {
  return (
    <div class="figure">
      <span class="figure-value">{value.toLocaleString()}</span>
      <span class="figure-label">{label}</span>
      {note && <span class="figure-note">{note}</span>}
    </div>
  );
}

function PerfRow({ name, l }: { name: string; l: telemetry.Latency }) {
  const fmt = (ms: number) => (l.count ? (ms >= 1000 ? `${(ms / 1000).toFixed(1)} s` : `${ms} ms`) : '—');
  return (
    <tr>
      <td>{name}</td>
      <td>{fmt(l.p50)}</td>
      <td>{fmt(l.p95)}</td>
      <td class="muted">{l.count}</td>
    </tr>
  );
}

/** One bar per day; quiet tone, no axes. */
function Activity({ days, data }: { days: number; data: telemetry.DayCount[] }) {
  const series = useMemo(() => {
    const byDay = new Map(data.map((d) => [d.day, d.count]));
    const out: { day: string; count: number }[] = [];
    for (let i = days - 1; i >= 0; i--) {
      const d = new Date();
      d.setDate(d.getDate() - i);
      const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
      out.push({ day: key, count: byDay.get(key) ?? 0 });
    }
    return out;
  }, [days, data]);
  const max = Math.max(1, ...series.map((s) => s.count));
  const total = series.reduce((n, s) => n + s.count, 0);
  const label = (key: string) => new Date(`${key}T12:00`).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
  return (
    <section>
      <h2>
        Notes edited per day
        <span class="h2-aside muted">
          {total} in {days} days
        </span>
      </h2>
      <div class="activity" role="img" aria-label={`Notes edited per day: ${total} in ${days} days`}>
        {series.map((s, i) => (
          <span
            key={s.day}
            class="activity-bar"
            data-empty={s.count === 0}
            data-today={i === series.length - 1}
            title={`${label(s.day)}: ${s.count} ${s.count === 1 ? 'note' : 'notes'}`}
            style={{ '--h': s.count / max } as any}
          />
        ))}
      </div>
      <div class="activity-axis">
        <span>{label(series[0].day)}</span>
        <span>Today</span>
      </div>
    </section>
  );
}
