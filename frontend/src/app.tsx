import { useEffect } from 'preact/hooks';
import { bind, onEscape } from './lib/keys';
import { newNote, openLatest } from './state/notes';
import { refreshContext } from './state/context';
import { reloadTree, toggleSidebar } from './state/tree';
import { loadSettings } from './state/settings';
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
    ];
    return () => unbind.forEach((u) => u());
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
    </>
  );
}
