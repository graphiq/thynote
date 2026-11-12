import { useEffect, useRef, useState } from 'preact/hooks';
import { resolve, type Approval } from '../../state/agent';
import { Icon } from '../../ui/Icon';

/** The human gate. Shows exactly what would be sent or changed. */
export function ApprovalCard({ approval }: { approval: Approval }) {
  const [expanded, setExpanded] = useState(false);
  const allowRef = useRef<HTMLButtonElement>(null);
  useEffect(() => allowRef.current?.focus(), []);
  const hasPreview = approval.preview && approval.preview !== approval.action;

  return (
    <div class="approval" role="group" aria-label="Approval needed" aria-describedby={`appr-${approval.id}`}>
      <div class="approval-head" id={`appr-${approval.id}`}>
        <Icon name="lock" size={15} />
        <span>{approval.action}</span>
      </div>
      <p class="approval-reason">{approval.reason}</p>
      {hasPreview && (
        <div class="approval-preview" data-expanded={expanded}>
          <pre>{approval.preview}</pre>
          {!expanded && approval.preview.length > 280 && (
            <button class="approval-more" onClick={() => setExpanded(true)}>
              Show everything that would be sent
            </button>
          )}
        </div>
      )}
      <div class="approval-actions">
        <button class="quiet-btn" onClick={() => resolve(approval.id, 'deny')}>
          Don't allow
        </button>
        <span class="approval-spacer" />
        <button class="quiet-btn" data-strong onClick={() => resolve(approval.id, 'run')} title="Allow this tool again without asking, for this request only">
          Allow for this request
        </button>
        <button ref={allowRef} class="quiet-btn" data-accent onClick={() => resolve(approval.id, 'once')}>
          Allow once
        </button>
      </div>
    </div>
  );
}
