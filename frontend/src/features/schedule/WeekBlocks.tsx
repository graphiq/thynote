import { Schedule, type schedule } from '../../lib/api';
import { day, minutesToClock } from '../../lib/time';
import { Icon } from '../../ui/Icon';
import { pretty } from '../../lib/format';

export const weekdays = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

export function WeekBlocks({ blocks, onChanged }: { blocks: schedule.Block[]; onChanged: () => void }) {
  if (blocks.length === 0) {
    return <p class="muted help">Add the things you do every week, like classes or meetings.</p>;
  }
  return (
    <ul class="rows">
      {blocks.map((b) => (
        <li key={b.id} class="row">
          <span class="row-time">
            {weekdays[b.weekday]} {minutesToClock(b.startMin)}–{minutesToClock(b.endMin)}
          </span>
          <span class="row-main">{b.title}</span>
          {b.validUntil && <span class="muted">until {day(b.validUntil)}</span>}
          <span class="row-folder static">
            <Icon name="folder" size={14} />
            {pretty(b.folder || b.title)}
          </span>
          <button
            class="icon-btn row-hover"
            title="Remove"
            onClick={async () => {
              await Schedule.DeleteBlock(b.id);
              onChanged();
            }}
          >
            <Icon name="trash" size={16} />
          </button>
        </li>
      ))}
    </ul>
  );
}
