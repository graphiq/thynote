import { useEffect, useState } from 'preact/hooks';
import { Agent, type agent } from '../../lib/api';

type Sent = { role: string; content: string; toolName?: string };

/** The decision log for one run, readable: what was sent, what ran, who approved. */
export function Trace({ runId }: { runId: string }) {
  const [events, setEvents] = useState<agent.TraceEvent[] | null>(null);
  useEffect(() => {
    Agent.Trace(runId).then((t) => setEvents(t ?? []));
  }, [runId]);
  if (!events) return <div class="trace muted">Loading…</div>;

  let provider = '';
  return (
    <ol class="trace">
      {events.map((e) => {
        const d = e.data as Record<string, any>;
        switch (e.kind) {
          case 'request':
            provider = `${d.provider} · ${d.model}`;
            return (
              <li key={e.seq}>
                <span class="trace-kind">Request</span> to {provider} ({d.locality})
                {d.context && <span class="muted"> · context “{d.context}”</span>}
              </li>
            );
          case 'model_call': {
            const sent = (d.sent ?? []) as Sent[];
            return (
              <li key={e.seq}>
                <details>
                  <summary>
                    <span class="trace-kind">Step {d.step}</span> sent {sent.length} message{sent.length === 1 ? '' : 's'} ·{' '}
                    {d.ms} ms{d.error && <span class="trace-error"> · {d.error}</span>}
                  </summary>
                  {sent.map((m, i) => (
                    <div key={i} class="trace-sent">
                      <span class="label">{m.toolName ? `${m.role} · ${m.toolName}` : m.role}</span>
                      <pre>{m.content}</pre>
                    </div>
                  ))}
                </details>
              </li>
            );
          }
          case 'approval_requested':
            return (
              <li key={e.seq}>
                <span class="trace-kind">Asked you</span> {d.action}
              </li>
            );
          case 'approval_resolved':
            return (
              <li key={e.seq}>
                <span class="trace-kind">You</span> {d.decision === 'deny' ? 'declined' : 'allowed'}
              </li>
            );
          case 'tool_result':
            return (
              <li key={e.seq}>
                <details>
                  <summary>
                    <span class="trace-kind">{d.declined ? 'Skipped' : 'Ran'}</span> {d.action ?? d.tool}
                    {d.error && <span class="trace-error"> · {d.error}</span>}
                  </summary>
                  {d.output && <pre>{d.output}</pre>}
                </details>
              </li>
            );
          case 'limit':
            return (
              <li key={e.seq}>
                <span class="trace-kind">Limit</span> {d.limit}
              </li>
            );
          case 'error':
            return (
              <li key={e.seq}>
                <span class="trace-kind">Error</span> <span class="trace-error">{d.message}</span>
              </li>
            );
          case 'final':
            return (
              <li key={e.seq}>
                <span class="trace-kind">Finished</span> {d.status}
              </li>
            );
          default:
            return null;
        }
      })}
    </ol>
  );
}
