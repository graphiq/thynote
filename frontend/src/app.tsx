import { useEffect } from 'preact/hooks';
import { bind, onEscape } from './lib/keys';
import { newNote, openLatest } from './state/notes';
import { refreshContext } from './state/context';
import { reloadTree, toggleSidebar } from './state/tree';
import { loadSettings, zoomBy } from './state/settings';
import { agentOpen, finderOpen, go, view } from './state/ui';
import { AgentPane } from './features/agent/AgentPane';
import { NotePage } from './features/editor/NotePage';
import { openFind } from './features/editor/Editor';
import { Finder } from './features/finder/Finder';
import { InsightsView } from './features/insights/InsightsView';
import { ModelsView } from './features/models/ModelsView';
import { ScheduleView } from './features/schedule/ScheduleView';
import { SettingsView } from './features/settings/SettingsView';
import { TasksView } from './features/tasks/TasksView';
import { TrashView } from './features/trash/TrashView';
import { HistoryDialog } from './features/editor/History';
import { TopBar } from './features/shell/TopBar';
import { Sidebar } from './features/tree/Sidebar';
import { ConfirmDialog, Toasts } from './ui/Feedback';
import { MenuLayer } from './ui/Menu';
import { PickerLayer } from './ui/Pickers';

export function App() {
  useEffect(() => {
    void loadSettings();
    void openLatest();
    void refreshContext();
    void reloadTree(); // titles for @mentions, even with the tree closed
    const unbind = [
      bind('mod+k', () => (finderOpen.value = !finderOpen.value)),
      bind('mod+n', () => void newNote()),
      bind('mod+\\', toggleSidebar),
      bind('mod+f', () => view.peek() === 'note' && openFind()),
      bind('mod+j', () => (agentOpen.value = !agentOpen.value)),
      bind('mod+,', () => go('settings')),
      bind('mod+shift+t', () => go('tasks')),
      // Zoom: = and + (with or without Shift, or the keypad), −, and 0 to reset.
      bind('mod+=', () => zoomBy(1)),
      bind('mod++', () => zoomBy(1)),
      bind('mod+shift++', () => zoomBy(1)),
      bind('mod+-', () => zoomBy(-1)),
      bind('mod+0', () => zoomBy(0)),
    ];
    // Ctrl + wheel (and touchpad pinch) zooms too, one step per notch.
    let lastWheel = 0;
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey) return;
      e.preventDefault();
      const now = performance.now();
      if (now - lastWheel < 120 || Math.abs(e.deltaY) < 1) return;
      lastWheel = now;
      zoomBy(e.deltaY < 0 ? 1 : -1);
    };
    window.addEventListener('wheel', onWheel, { passive: false });
    return () => {
      unbind.forEach((u) => u());
      window.removeEventListener('wheel', onWheel);
    };
  }, []);

  return (
    <div class="shell">
      <Sidebar />
      <main class="main">
        <TopBar />
        <div class="stage">
          <Stage />
        </div>
      </main>
      <AgentPane />
      {finderOpen.value && <Finder />}
      <Toasts />
      <ConfirmDialog />
      <HistoryDialog />
      <MenuLayer />
      <PickerLayer />
    </div>
  );
}

/** One focused screen at a time. The note stays mounted so the editor keeps its state. */
function Stage() {
  const v = view.value;
  useEffect(() => (v === 'note' ? undefined : onEscape(() => go('note'))), [v]);
  return (
    <>
      <div hidden={v !== 'note'} style={{ height: '100%' }}>
        <NotePage />
      </div>
      {v === 'tasks' && <TasksView />}
      {v === 'schedule' && <ScheduleView />}
      {v === 'settings' && <SettingsView />}
      {v === 'insights' && <InsightsView />}
      {v === 'models' && <ModelsView />}
      {v === 'trash' && <TrashView />}
    </>
  );
}
