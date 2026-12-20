import { useEffect, useState } from 'preact/hooks';
import { until } from '../../lib/format';
import { modLabel } from '../../lib/keys';
import { activeContext } from '../../state/context';
import { current, deleteOpen, newNote, sealed } from '../../state/notes';
import { focused, splitPane } from '../../state/split';
import { sidebarOpen, toggleSidebar } from '../../state/tree';
import { agentOpen, finderOpen, go, view, type View } from '../../state/ui';
import { Icon, type IconName } from '../../ui/Icon';
import { Ring } from '../../ui/Ring';
import { NoteCrumbs } from './NoteCrumbs';
import { historyOpen } from '../editor/History';
import { exportOpen } from '../export/ExportDialog';
import { closeVault, lockNote, removeLock, vault } from '../../state/vault';
import { closePane } from '../../state/session';
import './shell.css';
import { ASSISTANT } from '../../lib/assistant';

const viewNames: Partial<Record<View, string>> = {
  tasks: 'Tasks',
  schedule: 'Schedule',
  settings: 'Settings',
  insights: 'Usage',
  models: 'Local models',
  trash: 'Trash',
};

/** Where you are on the left; what's happening and what you can do on the right. */
export function TopBar() {
  const v = view.value;
  return (
    <header class="topbar">
      <nav class="topbar-left">
        <button class="icon-btn" title={`Notes & folders (${modLabel} T)`} aria-pressed={sidebarOpen.value} onClick={toggleSidebar}>
          <Icon name="sidebar" />
        </button>
        <Crumbs />
      </nav>
      <div class="topbar-right">
        <ContextChip />
        <button class="icon-btn" title={`New note (${modLabel} N)`} onClick={() => void newNote()}>
          <Icon name="write" />
        </button>
        <button class="icon-btn" title={`Find (${modLabel} K)`} onClick={() => (finderOpen.value = true)}>
          <Icon name="search" />
        </button>
        <button class="icon-btn" title={`Tasks (${modLabel} Shift T)`} aria-pressed={v === 'tasks'} onClick={() => go(v === 'tasks' ? 'note' : 'tasks')}>
          <Icon name="tasks" />
        </button>
        <More />
        <span class="topbar-gap" />
        <button
          class="icon-btn"
          data-assistant
          title={`${ASSISTANT}, your assistant (${modLabel} D)`}
          aria-pressed={agentOpen.value}
          onClick={() => (agentOpen.value = !agentOpen.value)}
        >
          <Icon name="assistant" />
        </button>
      </div>
    </header>
  );
}

/** On a note: its folder and state. Elsewhere: a way back and the screen's name. */
function Crumbs() {
  const v = view.value;
  if (v === 'note') return <NoteCrumbs />;
  return (
    <div class="crumbs">
      <button class="crumb" onClick={() => go('note')} title="Back to the note">
        <Icon name="back" size={13} />
      </button>
      <span class="crumb-here">{viewNames[v]}</span>
    </div>
  );
}

/** What the schedule says you're doing now. Accent, because it decides where notes go. */
function ContextChip() {
  const ctx = activeContext.value;
  if (!ctx) return null;
  const left = until(ctx.endsAt);
  return (
    <button class="context-chip" title={`${ctx.title}${left ? ` · ${left} left` : ''} · new notes go to ${ctx.folder}`} onClick={() => go('schedule')}>
      <Ring start={ctx.startsAt} end={ctx.endsAt} />
      <span class="context-title">{ctx.title}</span>
      {left && <span class="context-until">{left} left</span>}
    </button>
  );
}

function More() {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !(e.target as HTMLElement).closest('.more') && setOpen(false);
    window.addEventListener('mousedown', close);
    return () => window.removeEventListener('mousedown', close);
  }, [open]);
  const item = (icon: IconName, label: string, run: () => void, hint?: string, danger?: boolean) => (
    <button
      class="popover-item"
      data-danger={danger}
      onClick={() => {
        setOpen(false);
        run();
      }}
    >
      <Icon name={icon} size={16} />
      {label}
      {hint && <span class="popover-hint">{hint}</span>}
    </button>
  );
  return (
    <div class="more">
      <button class="icon-btn" title="More" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Icon name="more" />
      </button>
      {open && (
        <div class="popover popover-right">
          {item('gear', 'Settings', () => go('settings'), `${modLabel} ,`)}
          {item('calendar', 'Schedule & calendars', () => go('schedule'))}
          {item('cpu', 'Local models', () => go('models'))}
          {item('chart', 'Usage & performance', () => go('insights'))}
          {vault.value.open && vault.value.locked > 0 && item('lock', 'Lock my notes now', () => void closeVault())}
          {view.value === 'note' && current.value && <hr class="menu-divider" />}
          {view.value === 'note' && current.value && !sealed.value && item('clock', 'Version history', () => (historyOpen.value = true))}
          {view.value === 'note' && current.value && !sealed.value && item('download', 'Export note', () => (exportOpen.value = true))}
          {view.value === 'note' &&
            current.value &&
            (current.value.locked
              ? item('lock', 'Remove lock', () => void removeLock(current.peek()!.id))
              : item('lock', 'Lock note', () => void lockNote(current.peek()!.id)))}
          {view.value === 'note' && current.value && item('splitRight', 'Split view', () => void splitPane(), `${modLabel} Shift D`)}
          {view.value === 'note' && current.value && item('close', 'Close note', () => void closePane(), `${modLabel} W`)}
          {view.value === 'note' && current.value && item('trash', 'Delete note', () => void deleteOpen(focused.peek()), undefined, true)}
        </div>
      )}
    </div>
  );
}
