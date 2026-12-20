import { useEffect, useLayoutEffect, useRef } from 'preact/hooks';
import { bind, isMac, onEscape } from './lib/keys';
import { newNote, sealed } from './state/notes';
import { closePane, goBack, goForward, restoreSession } from './state/session';
import { refreshVault } from './state/vault';
import { refreshContext } from './state/context';
import { reloadTree, toggleSidebar } from './state/tree';
import { loadSettings, zoomBy } from './state/settings';
import { followRoom } from './state/panes';
import { cyclePane, splitPane } from './state/split';
import { agentOpen, finderOpen, go, view } from './state/ui';
import { AgentPane } from './features/agent/AgentPane';
import { Panes } from './features/editor/Panes';
import { openFind } from './features/editor/Editor';
import { Finder } from './features/finder/Finder';
import { InsightsView } from './features/insights/InsightsView';
import { ModelsView } from './features/models/ModelsView';
import { ScheduleView } from './features/schedule/ScheduleView';
import { SettingsView } from './features/settings/SettingsView';
import { TasksView } from './features/tasks/TasksView';
import { TrashView } from './features/trash/TrashView';
import { VaultDialog } from './features/vault/VaultDialog';
import { HistoryDialog } from './features/editor/History';
import { ExportDialog } from './features/export/ExportDialog';
import { TopBar } from './features/shell/TopBar';
import { Sidebar } from './features/tree/Sidebar';
import { ConfirmDialog, Toasts } from './ui/Feedback';
import { MenuLayer } from './ui/Menu';
import { PickerLayer } from './ui/Pickers';

export function App() {
  const shell = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => followRoom(shell.current!), []);
  useEffect(() => {
    void loadSettings();
    void refreshVault();
    void restoreSession(); // the note and panes from last time
    void refreshContext();
    void reloadTree(); // titles for @mentions, even with the tree closed
    const unbind = [
      bind('mod+k', () => (finderOpen.value = !finderOpen.value)),
      bind('mod+n', () => void newNote()),
      bind('mod+t', toggleSidebar), // Ctrl+B is bold
      bind('mod+\\', toggleSidebar),
      bind('mod+f', () => {
        if (view.peek() === 'settings') document.querySelector<HTMLInputElement>('.settings-search input')?.select();
        else if (view.peek() === 'note' && !sealed.peek()) openFind();
      }),
      bind('mod+d', () => (agentOpen.value = !agentOpen.value)),
      bind('mod+j', () => (agentOpen.value = !agentOpen.value)),
      bind('mod+w', () => view.peek() === 'note' && void closePane()),
      bind('mod+shift+d', () => view.peek() === 'note' && void splitPane()),
      bind('f6', () => view.peek() === 'note' && cyclePane(1)),
      bind('shift+f6', () => view.peek() === 'note' && cyclePane(-1)),
      bind('mod+,', () => go('settings')),
      bind('mod+shift+t', () => go('tasks')),
      // Zoom: = and + (with or without Shift, or the keypad), −, and 0 to reset.
      bind('mod+=', () => zoomBy(1)),
      bind('mod++', () => zoomBy(1)),
      bind('mod+shift++', () => zoomBy(1)),
      bind('mod+-', () => zoomBy(-1)),
      bind('mod+0', () => zoomBy(0)),
      // Back and forward through opened notes. On macOS Option+arrows move
      // by word while typing, so it's ⌘[ and ⌘] there, as in browsers.
      ...(isMac
        ? [bind('mod+[', goBack), bind('mod+]', goForward)]
        : [bind('alt+arrowleft', goBack), bind('alt+arrowright', goForward)]),
    ];
    // The mouse's own back and forward buttons do the same.
    const onMouse = (e: MouseEvent) => {
      if (e.button !== 3 && e.button !== 4) return;
      e.preventDefault();
      e.button === 3 ? goBack() : goForward();
    };
    window.addEventListener('mouseup', onMouse);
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
      window.removeEventListener('mouseup', onMouse);
    };
  }, []);

  return (
    <div class="shell" ref={shell}>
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
      <ExportDialog />
      <VaultDialog />
      <MenuLayer />
      <PickerLayer />
    </div>
  );
}

/** One focused screen at a time. The notes stay mounted so their editors keep their state. */
function Stage() {
  const v = view.value;
  useEffect(() => (v === 'note' ? undefined : onEscape(() => go('note'))), [v]);
  return (
    <>
      <div hidden={v !== 'note'} style={{ height: '100%' }}>
        <Panes />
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
